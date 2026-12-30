// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

// Package netfetch is the one HTTP policy every core fetch shares: a settable per-request timeout, a settable attempt count and bounded backoff with jitter.
package netfetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"kiota.ch/projectfile/core/v2/internal/genlog"
)

// DefaultTimeout bounds one request attempt until SetTimeout changes it (10 s).
const DefaultTimeout time.Duration = 10_000_000_000

// DefaultAttempts is the total tries per request, counting the first, until SetAttempts changes it (6).
const DefaultAttempts = 6

// baseDelay doubles between attempts; MaxDelay caps the growth (250 ms and 4 s).
const (
	baseDelay time.Duration = 250_000_000
	MaxDelay  time.Duration = 4_000_000_000
)

// MaxRetryAfter caps the wait a server's Retry-After may impose before the next attempt (30 s).
const MaxRetryAfter time.Duration = 30_000_000_000

var (
	timeout  atomic.Int64
	attempts atomic.Int64
	requests atomic.Int64
)

func init() {
	timeout.Store(int64(DefaultTimeout))
	attempts.Store(int64(DefaultAttempts))
}

// SetTimeout sets the per-attempt timeout; zero or less restores DefaultTimeout.
func SetTimeout(d time.Duration) {
	if d <= 0 {
		d = DefaultTimeout
	}
	timeout.Store(int64(d))
}

// Timeout reports the per-attempt timeout in force.
func Timeout() time.Duration { return time.Duration(timeout.Load()) }

// SetAttempts sets the total tries per request; one or less restores DefaultAttempts.
func SetAttempts(n int) {
	if n < 1 {
		n = DefaultAttempts
	}
	attempts.Store(int64(n))
}

// Attempts reports the total tries per request in force.
func Attempts() int { return int(attempts.Load()) }

// Requests reports how many calls Do has served since the last ResetRequests; retries count once.
func Requests() int64 { return requests.Load() }

// ResetRequests zeroes the request counter.
func ResetRequests() { requests.Store(0) }

// Sleep waits d on the shared schedule and reports whether the caller may try again.
func Sleep(ctx context.Context, d time.Duration) bool { return sleep(ctx, d) }

// Delay reports the wait before attempt (1-based), which doubles per attempt and carries jitter so a fleet of concurrent callers does not retry in lockstep.
func Delay(attempt int) time.Duration {
	attempt = max(attempt, 1)
	delay := baseDelay
	for i := 1; i < attempt && delay < MaxDelay; i++ {
		delay *= 2
	}
	jitter := time.Duration(jitterN(int64(baseDelay) + 1)) // #nosec G404 -- non-crypto retry jitter
	return delay + jitter
}

// jitterN draws the jitter of one wait; a variable so tests pin the draw.
var jitterN = mrand.Int64N

// sleep waits d and reports whether the caller may try again; a variable so tests skip the wait.
var sleep = defaultSleep

func defaultSleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// NoBackoff drops the wait between attempts for a sibling package's tests and returns the restore.
func NoBackoff() (restore func()) {
	sleep = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	return func() { sleep = defaultSleep }
}

// Do sends req through c, retrying transport errors, 5xx and 429 with backoff and jitter, waiting at least a Retry-After the server sent; a replayable body is resent whole on every attempt through req.GetBody, so a retried POST is never sent empty; a body that cannot be replayed is sent once and a retryable failure is then reported as such instead of redelivering a drained stream.
func Do(c *http.Client, req *http.Request) (*http.Response, error) {
	requests.Add(1)
	total, replayable := Attempts(), req.Body == nil || req.GetBody != nil
	var asked time.Duration
	for attempt := 1; attempt > 0; attempt++ { // attempt > 0: a counter that runs backwards ends the loop
		if attempt > 1 {
			if !replayable {
				return nil, fmt.Errorf("request body cannot be replayed, so attempt %d was the last", attempt-1)
			}
			if !sleep(req.Context(), max(Delay(attempt), asked)) {
				return nil, fmt.Errorf("http %s %s: %w", req.Method, req.URL.Redacted(), req.Context().Err())
			}
			genlog.Debug("http retry", "url", req.URL.Redacted(), "attempt", attempt, "of", total)
			if err := rewind(req); err != nil {
				return nil, err
			}
		}
		ctx, cancel := context.WithTimeout(req.Context(), Timeout())
		resp, err := c.Do(req.Clone(ctx)) // #nosec G704 -- the caller owns the URL: a user-authored include, the fixed SPDX host, or the forge the user listed
		if err != nil {
			cancel()
			genlog.Debug("http attempt failed", "url", req.URL.Redacted(), "attempt", attempt, "of", total, "err", err.Error())
			if req.Context().Err() != nil || !transient(err) || attempt == total {
				return nil, err
			}
			continue
		}
		if retryable(resp.StatusCode) && attempt < total {
			asked = retryAfter(resp.Header, time.Now())
			genlog.Debug("http retryable status", "url", req.URL.Redacted(), "attempt", attempt, "of", total, "status", resp.StatusCode, "retry_after", asked)
			drain(resp.Body)
			cancel()
			continue
		}
		resp.Body = cancelOnClose{resp.Body, cancel}
		return resp, nil
	}
	return nil, errors.New("netfetch: the attempt counter left its retry budget")
}

// retryable reports a status worth another attempt: a server error or a rate limit.
func retryable(code int) bool {
	return code/100 == 5 || code == http.StatusTooManyRequests
}

// retryAfter reads a Retry-After header, delay-seconds or HTTP-date relative to now, as a wait clamped to [0, MaxRetryAfter].
func retryAfter(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if secs, err := strconv.Atoi(v); err == nil {
		return min(max(time.Duration(min(secs, int(MaxRetryAfter/time.Second)))*time.Second, 0), MaxRetryAfter)
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(t.Sub(now), 0), MaxRetryAfter)
	}
	return 0
}

// rewind restores req.Body from its GetBody snapshot so the next attempt sends the same bytes as the first.
func rewind(req *http.Request) error {
	if req.Body == nil || req.GetBody == nil {
		return nil
	}
	body, err := req.GetBody()
	if err != nil {
		return fmt.Errorf("rewind request body: %w", err)
	}
	req.Body = body
	return nil
}

// drain empties a body the retry discards so the underlying connection returns to the pool.
func drain(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 1<<16)) // #nosec G110 -- a discarded body, bounded so it cannot grow
	_ = body.Close()
}

// transient reports a failure worth retrying: a network error, a timeout or a dropped connection, never a client policy refusal.
func transient(err error) bool {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		err = ue.Err
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
}

// cancelOnClose releases the attempt's timeout context once the caller is done with the body.
type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

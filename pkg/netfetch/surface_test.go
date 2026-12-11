// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

package netfetch_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"kiota.ch/projectfile/core/v2/pkg/netfetch"
)

// TestNoBackoffSkipsTheWait pins the exported test helper: a wait under it returns at once.
func TestNoBackoffSkipsTheWait(t *testing.T) {
	restore := netfetch.NoBackoff()
	t.Cleanup(restore)

	start := time.Now()
	assert.True(t, netfetch.Sleep(context.Background(), time.Hour))
	assert.Less(t, time.Since(start), time.Second, "NoBackoff must drop the wait")
}

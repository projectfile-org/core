<!--
SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>

SPDX-License-Identifier: MIT
-->

# projectfile/core — agent guide

## Purpose

The **projectfile document backend** — a pure Go **library**: read, query,
mutate, convert, and validate `projectfile.{toml,yaml,json}`. External consumers
import the `pkg/*` façades (below); core has **no `package main`**.

> **Core 2.0 cut (2026-07-20):** the bridge-owned typed shapes of projectfile
> extension namespaces (citation, readme, forge, funding, codeowners,
> contributing, support, security, release, conventions, cli-derive, ignores,
> vulnerabilities, editors) and their accessors moved to the sibling
> `projectfile/bridge` module's `internal/pfmodel` package. The contract for
> staying in core is now strict: every exported symbol is used by ≥2 of the
> three consumers (cli, bridge, pf-ci), or is a defensible generic
> primitive (the document model, read/write/include/optimize machinery,
> `rawdoc`, `spdx`, `Toggle`+`ParseToggle`). Bridge-only repository/link/people
> helpers (`PrimaryRepository`, `LinkByType`, `ContactEmail`, `ForgePersonHandle`,
> …) moved with them.
>
> Earlier cuts already moved the CLI (`get`/`set`/… — now in
> [../cli/AGENTS.md](../cli/AGENTS.md)) and the projection/detection layer
> (`bridge`/`forge`/`scan`/`init` — now in
> [../bridge/AGENTS.md](../bridge/AGENTS.md)). This file documents the backend
> only; the bridge-authoring, render-algorithm, and CLI-command sections that
> used to live here describe code that has since moved and were trimmed.

No entry point — core is a library. Iterate on core with
`go build ./...` / `go test ./...`; build the binaries from `../cli` and
`../bridge`.

## Repository layout

```text
projectfile/core/
├── go.mod / go.sum       Go module (module path: kiota.ch/projectfile/core)
├── Makefile              m6e bootstrap + lint hook-ins (pure library: no image build)
├── projectfile.yaml      Dogfooding: this project's own projectfile
├── docs/                 Design docs: CONFORMANCE.md, CONSUMER-PLAN.md, MAKEFILE.md
├── reports/              Lint/scan reports (gitignored)
├── internal/             All implementation code (not importable externally)
├── pkg/                  Public façade for external consumers
└── .makefile/            m6e submodule (build framework)
```

No `main.go`, no `dist/`, no `Dockerfile` — core is a pure library. The
binaries that used to live here moved to `../cli` (`pf-cli`) and `../bridge`
(`pf-bridge`) in earlier cuts.

## Package map

```text
internal/                  (backend implementation — not importable externally)
├── projectfile/        Document model, Read, Write (format-dispatch), MergePeople,
│                       Clone, include resolution, Optimize (StripRedundant), the
│                       generic extension-namespace primitives (LookupExtension/
│                       SetExtension). The typed shapes of individual
│                       org.projectfile.* namespaces and their accessors live in
│                       bridge/internal/pfmodel, not here.
├── rawdoc/             Lossless round-trip primitives (OrderedJSON, YAMLNode, OrderedTOML)
├── spdx/               SPDX boilerplate resolver — registered corpus → XDG cache → upstream
├── genlog/             Structured log surface (charm log v2): OTEL levels, results on stdout, trace on stderr, one colour decision
├── netfetch/           HTTP policy of every core fetch: settable per-attempt timeout, settable attempt count, bounded backoff+jitter retry
├── pflock/             File-based locking (gofrs/flock) for concurrent runs on same projectfile
├── userconfig/         XDG config reader ($XDG_CONFIG_HOME/projectfile/cli.toml) — identity + generate defaults
├── selector/           Generic bubbletea picker — reused by cli usersetup + bridge picker/scaffold via pkg/selector
├── interp/             Spec §3.8 `${…}` interpolation over a document (balanced braces, `$$`, fan-out, spans, `| env` filter, verbatim passthrough, SCOPES)
├── fieldpath/          Dotted-path + bracket grammar for get/set/add/del
├── mergepatch/         RFC 7386 merge of one decoded value over another, inputs untouched
└── cache/              Shared-slot view every cache command renders (status, purge, include warm)

pkg/                    Public façades (zero-cost re-exports of internal/*) — the
│                       three library consumers (cli, bridge, pf-ci) import
│                       these, never internal/
├── projectfile/        read + write + document model + generic extension primitives
├── genlog/             structured logging surface (+ SetQuiet/SetVerbose/SetOutput/SetResultOutput/SetColor)
├── netfetch/           SetTimeout/Timeout/SetAttempts/Attempts/Do/Sleep/Delay/Requests/ResetRequests (the --timeout and --attempts knobs, the shared retry, the --timing request count)
├── rawdoc/             lossless round-trip primitives (Document.Rest)
├── userconfig/         XDG config load/path/private-host (+ Config round-trip for setup)
├── spdx/               license text + expression helpers (+ cache Status/WarmAll/CachedIDs)
├── cache/              shared-slot status/purge/warm (Root/Status/PurgeAll/WarmIncludesDir)
├── selector/           bubbletea picker/fill
├── pflock/             file lock
├── fieldpath/          dotted-path grammar + resolve/mutate
└── mergepatch/         RFC 7386 Apply
```

There is no longer an `internal/target/`, `internal/sync/`,
`internal/generators/`, or `internal/bridge/` in core — the projection layer,
the bridge registry, and every per-bridge handler live in `../bridge`. The
typed shapes of projectfile extension namespaces (citation, readme, forge,
funding, …) and their accessors live in `../bridge/internal/pfmodel`.

## SPDX boilerplate (`internal/spdx/`)

`spdx.Text(id, opts)` resolves an SPDX ID with lookup order:

1. Embedded set: `<id>.txt` in the `fs.FS` a consumer registered via `spdx.SetEmbedded`. Skipped when none is registered.
1. XDG cache: `${XDG_CACHE_HOME:-~/.cache}/pf/spdx/<id>.txt` (one shared slot every pf-* binary reads and writes).
1. Upstream fetch from
    `raw.githubusercontent.com/spdx/license-list-data/main/text/<id>.txt` through `netfetch`. Skipped when `opts.Offline`.

Cache writes are temp+rename, and an empty cache entry is discarded as a miss (refetched online, `ErrOffline` offline) — a kill mid-write can no longer poison the slot, and `CachedIDs`/`Status`/`WarmAll` never count an empty file.

`spdx.Substitute` is best-effort for the common placeholder families:
`[year]`, `<year>`, `[fullname]`, `[name of copyright owner]`,
`[name of author]`, plus the angle-bracket MIT/BSD variants
(`<copyright holders>`, `<copyright holder>`, `<owner>`). Exotic
templates may need post-edits.

Error sentinels (use `errors.Is`): `ErrOffline`, `ErrCompound`, `ErrUnknown`.

Compound-expression helpers:

- `SplitCompound(id) (terms []string, conjunction string)` — splits on `OR` and `AND` (WITH stays opaque). Returns `("", "")` for a single ID. OR takes precedence over AND when both are present.
- `StripException(id) string` — removes trailing `WITH <exception>` from a single SPDX ID; no-op for plain IDs.

CFF license mapping (CFF 1.2.0):

- Single SPDX ID → scalar `license: MIT`
- OR compound (`MIT OR Apache-2.0`) → array `license: [MIT, Apache-2.0]` (CFF multi-license = OR semantics)
- AND compound / WITH → skipped (CFF cannot represent conjunctive licenses or exceptions)
- `LicenseToString(any) string` normalises both scalar and array shapes back to an SPDX expression string

**Core ships no licence texts.** The corpus is DATA the consumer registers with
`spdx.SetEmbedded(fsys)`; core owns only the algorithm. Tier 1 reads `<id>.txt`
at the root of the registered `fs.FS`, and a consumer that registers nothing
starts at the cache tier — `EmbeddedIDs()` then honestly reports zero rather
than failing.

The rule that forces this: a licence corpus is a **build artifact** of whoever
renders LICENSE files, and core is a consumed library whose consumers compile it
from the immutable module cache, where no build step could fetch one. Vendoring
it in core would mean tracking ~2000 lines of third-party text in a repository
that never reads them — so the corpus lives with its only consumer,
[`../bridge`](../bridge/AGENTS.md), which is a **binary** and therefore has a
build that can fetch it. (Historic trap: `cbf230e` untracked the texts while the
embed still lived here, which shipped an EMPTY `embedded/` in `core/v2@v2.0.0`
and broke every offline consumer. Untracking was right; the embed was in the
wrong repo.)

## Offline mode + include resolution

Core's network-facing resolvers (SPDX boilerplate, HTTP includes) honour an
`Offline` toggle carried on `ReadOptions`/`spdx.Options`. When set, all
network fetches are refused:

- **SPDX**: skips upstream fetch; uses embedded set + XDG cache only. Returns `ErrOffline` when the ID is in neither.
- **Includes**: HTTP(S) URLs in `includes` are resolved from XDG cache only. Uncached includes are skipped with a warning (partial data > hard stop).

The `--offline` / `--fail-on` CLI flags themselves live in the consumer
modules (cli, bridge); core exposes the plumbing (`ReadOptions.Offline`,
`ReadOptions.FailOn` — `IncludeFailLevel`: `FailOnError` | `FailOnWarning`)
they thread in.

### Missing local includes (`FailOn`)

A local include that does not exist on disk is a **soft failure**, not a hard
one: the file may be transiently absent (e.g. an m6e include being fixed in
parallel while m6e-sync consumes it). `ReadOptions.FailOn` sets the minimum
include-resolution severity that aborts a read:

- `FailOnError` (default) — a missing local include is **warned and skipped** (`WARN include skipped (not found)`); partial data still resolves. This is what keeps m6e-sync unblocked while an include is being fixed upstream.
- `FailOnWarning` — a missing local include **aborts** the read, restoring the pre-lenient strict behaviour.

Other include failures (parse errors, HTTP errors, cycles, permission denied)
are always hard errors regardless of the flag. `fetchLocalInclude` classifies
an `os.IsNotExist` read as the soft case. Offline-uncached HTTP includes
remain warn-and-skip always.

### Recursive includes

Includes resolve **recursively** (spec §4.9a): an included document MAY itself
declare `includes`, which are resolved before the including document is merged.
A relative path inside an included document resolves against THAT document’s
directory (a fragment pulled from a subdirectory can reference its siblings),
not the root. `resolveIncludes` walks the chain to a fixed point via the shared
`resolveIncludesChain` helper; `ResolveIncludesOnly` (optimize) and
`AllHTTPIncludes` (cache warm) reuse it, so transitive contributions reach
every consumer. Each level’s direct includes fetch concurrently over one
shared `http.Client` (bounded, merged in declared order), so siblings never
pay sequential round trips.

Cycle detection uses an **ancestor stack** (the set of document identity keys
on the current resolution path), not a visited set: a key is added on descent
and removed on return. A **cycle** (a document on its own ancestor path —
direct or indirect, local or HTTP) is rejected with a clear error; a
**diamond** (the same document reached through two independent branches) is
NOT a cycle and resolves on each branch. `deepMerge` **deduplicates** the
generic-slice merge by deep equality, so a diamond (or a base + an include
declaring the same list value) surfaces the value once, not twice. Identity
key for cycles: the URL for HTTP includes, the absolute resolved path for
local includes.

### Pinned includes

An `includes` entry is a string or a `{url, sha256}` mapping (spec §4.9). The typed
`Document` keeps `Includes []string` and carries the pins beside it in `IncludePins`
(URL → digest), so a typed write re-emits the mapping form. Every body a pinned entry
resolves to — fetched, fresh cache, 304, stale fallback, offline, local file — is
verified; a cached copy that misses the pin is refetched online and rejected offline.
`PinIncludes` stamps the digest of what the server returns now (it forces a refetch)
and is what `pf-cli includes pin` calls.

### 3-tier lookup pattern (SPDX + includes)

Both the SPDX resolver and the HTTP include fetcher follow the same pattern:

1. **Embedded set** (the consumer's registered corpus, zero I/O; SPDX only).
1. **XDG cache**: `${XDG_CACHE_HOME:-~/.cache}/pf/<spdx|includes>/` — one shared slot every pf-* binary reads and writes, so a purge in one clears the cache the others also read.
1. **Network fetch** → write to cache → return. Skipped when `Offline` is set.

### HTTP fetch defenses (includes)

- **Timeout and retry**: every fetch goes through `netfetch.Do` — `netfetch.Timeout()` per attempt (10 s until `SetTimeout`), `netfetch.Attempts()` total tries (6 until `SetAttempts`; a request body is replayed whole through `req.GetBody`, so a retried POST is never sent empty), doubling backoff from 250 ms capped at `netfetch.MaxDelay` with jitter on network errors, timeouts, 5xx and 429. The default schedule waits 0.5 s, 1 s, 2 s, 4 s and 4 s, each plus up to 250 ms of jitter, so the whole retry budget is ≈11.5–12.75 s and outlasts a forge or proxy restart of a few seconds; a permanently dead endpoint still reports after that budget (plus the per-attempt timeouts). A 5xx or 429 `Retry-After` (seconds or HTTP-date) stretches the next wait, clamped at `netfetch.MaxRetryAfter` (30 s). Any other 4xx and a refused redirect return at once. A test package that exercises 5xx zeroes the wait with `netfetch.NoBackoff()` in `TestMain`.

The include network tier refuses to silently serve wrong content so users
see the real HTTP cause instead of a downstream YAML/JSON parse error:

- **Status hints**: non-2xx surfaces as `HTTP <code> (hint) for <url>`. Hints: 401 → authentication required, 403 → forbidden (repository may be private), 404 → not found, 429 → rate limited, 5xx → server error.
- **Cross-host redirect refusal**: a forge should never bounce raw content to another host; doing so is treated as an SSO/auth gateway.
- **HTML content-type refusal**: an include document is never HTML. A 200 OK with `text/html` is the signature of an auth/login wall reached after a same-host redirect (Forgejo/Gitea private-repo raw → `/user/login`).
- **One fetch per URL**: the network tier runs under a `pflock` on `<cache file>.lock`, waiting up to the whole netfetch retry budget (`Retry-After` included), so parallel renders (`fleet`, `mani`) wait for the first process and read its fresh cache instead of all hitting the forge (kiota answers a burst with 429). If the lock can’t be taken, the fetch goes ahead without it and logs a warning. `cache status` and `purge` skip `.lock` files.
- **Poisoned-cache self-heal**: an empty cache entry, or one that begins with `<!DOCTYPE` or `<html>`, is discarded on read and replaced by a fresh fetch. Bodies and sidecars are written to a temp file and renamed, so a concurrent reader never sees a truncated one.

### Cache management

Every pf-* binary shares one slot under `${XDG_CACHE_HOME:-~/.cache}/pf/` and
clears it via a `cache purge` command rather than hand-rolled `rm -rf`:

- **pf-cli cache** (cli module): includes only — `pf-cli cache status | warm [--force] | refresh | purge [url]`.
  SPDX is no longer cached here (see pf-bridge).
- **pf-bridge cache** (bridge module): SPDX + includes — `pf-bridge cache status | warm | purge`.
  `warm` drives `spdx.WarmAll` (which skips deprecated IDs — they have no
  upstream text file) and `AllHTTPIncludes`/`WarmInclude` from this package.

Includes carry a `<hash>.meta.json` sidecar holding the origin validators
(`ETag`, `Last-Modified`, `Cache-Control`, `Expires`) plus `fetched_at` and
`expires_at`. Freshness derives from the origin directives, floored at a
fallback TTL of 1 h (tunable via `ReadOptions.CacheTTL` or `$PF_CACHE_TTL`):
an origin `max-age`/`Expires` shorter than the fallback is bumped up to it,
an explicit `max-age=0`/`no-cache`/`no-store` still forces immediate
revalidation, and an origin offering a longer window than the fallback wins.
This exists because Forgejo's raw endpoint sends
`Cache-Control: private, max-age=300` on every response — honoring that
literally forced a network round-trip every 5 minutes across a fleet-wide
`pf-bridge check`, which is well inside a single run's wall time. A fresh
hit skips the network entirely, a stale entry revalidates with a conditional
request (`If-None-Match` / `If-Modified-Since`) and a 304 reuses the cached
body. A 5xx, 429 or network error against a cached entry serves stale and warns
instead of hard-failing; offline mode tolerates stale cached entries and
skips uncached ones. `pf-cli cache warm` benefits from 304s (one round-trip,
no body), `--force` revalidates regardless of freshness, and `cache purge
<url>` removes a single URL by hash. Legacy entries without sidecar meta are
treated as stale and revalidated on next read.

`spdx.Status`/`spdx.CacheDir`/`spdx.Purge` and the include
`IncludesCacheDir`/`IncludesSummarySummary`/`PurgeIncludes`/`PurgeInclude`
surface the resolved paths and counts to those commands.

### `ReadOptions` propagation

`projectfile.ReadWithOptions(dir, ReadOptions{Offline: true})` threads the
offline flag through include resolution. `ReadBase`/`ReadBaseFromPath` are
unaffected — they never resolve includes.

## Lossless round-trip

The rawdoc primitives carry a parsed source in key-order-preserving form so
the round-trip syncer bridges (in `../bridge`) can paint typed fields back
onto the original canvas without losing unknown keys. Each bridge's
`Document` carries a `Rest *rawdoc.X` field; `Read` populates both the typed
view and `Rest`, `Write` repaints typed fields onto `Rest`. Unknown keys
survive a full round-trip including freshly-created files when the in-memory
doc has been carrying its `Rest` through `Clone`.

| Format | Primitive     | Preserves                                      |
| ------ | ------------- | ---------------------------------------------- |
| JSON   | `OrderedJSON` | keys + key order                               |
| YAML   | `YAMLNode`    | keys + order + comments                        |
| TOML   | `OrderedTOML` | keys (no in-table comments — go-toml/v2 limit) |

## People dedup + merge

Identity key precedence via `projectfile.PersonIdentityKey`:

1. `orcid:` + normalized ORCID (strip `https://orcid.org/`, lowercase)
1. `email:` + lowercased email
1. `name:` + canonical display name

Merge rules (`projectfile.MergePeople`):

- **Roles**: set-union (existing-first, then incoming-only).
- **Non-role fields**: existing wins; if existing is empty, incoming fills.
- **Hard conflict** (both sides non-empty, different): record a
    `PersonConflict`, keep existing — caller emits one warning line to stderr.

### Include resolution path (`MergePeopleRaw` / `MergeOrganizationsRaw`)

`deepMerge` (used by `resolveIncludes`) exempts the reserved entity-list
keys `people` and `organizations` from the generic slice merge. Both are
merged by identity via the raw-map twins of `MergePeople` /
`MergeOrganizations`. All other slices are concatenated (loser first, then
winner) and **deduplicated by deep equality** — so a value a base and an
include both declare (or a document reached through two include branches of
a diamond) appears once. What the entity exemption enables: a base document
can carry project-scoped fields (`[[people]].from`, `[[people]].to`) on a
person whose identity, contact, and role fields arrive via an include — the
two records fold into one instead of duplicating and tripping the schema’s
required-field checks.

- Identity tiers are the same as `samePerson`/`sameOrg` (orcid decisive when both present → email match when both present → canonical name).
- Direction is `deepMerge`'s: **winner wins, loser fills**. Winner is the base document; losers are includes (in chain order, then base overlays).
- Roles are unioned **loser-first** (consistent with `deepMerge`'s general slice contract), not existing-first like the bridge sync `MergePeople`.
- Conflicts are **silent** — include resolution is a transparent composition step with no caller to receive a `[]PersonConflict`.
- Raw maps are used (no round-trip through typed `[]Person`) so unknown keys survive — include resolution runs before validate and must not mask the real schema error by silently dropping data.

To extend identity-aware merging to a new reserved list, add one case to
`mergeEntitySliceKey` in `include.go` and a `MergeXxxRaw` helper next to
`MergePeopleRaw` in `people.go`.

## Conventions

- **Core computes nothing but `${…}`.** A value composed out of other values is
    a TEMPLATE declared in a projectfile, expanded by `internal/interp`. Core
    holds no vocabulary of any domain — no image, no registry, no destination.
    The test: `rg 'image|registry|sink|docker' internal pkg --glob '!*_test.go'`
    matches prose only.

    This rule exists because the opposite accreted once. A path like
    `b19/ubuntu/resolute` was composed by a Go rule, then cut apart again by
    eight more (`image.{root,path,namespace,name,flatname,flatpath}`,
    `splitBasename`, `splitRoot`) so that templates could reach the pieces —
    a decomposer built to undo a composer, both in the general-purpose document
    backend. The fix was to DECLARE the pieces and compose them:

    ```yaml
    image: {org: b19, name: ${identity.name}, series: resolute, tag: latest}
    sinks:
      kiota: {ref: "kiota.ch/${org}/${name}-${series}:${tag}"}
    ```

    A new part is a new key. A new destination is a new template. Neither is a
    change here, and neither needs a release. When a rule seems to need Go, the
    missing capability is in the grammar or in the document — fix that instead.
- **Scopes are how a template stays readable and reusable.**
    `interp.ExpandIn(doc, tmpl, scopes...)` searches each scope's subtree before
    the root, so a template writes `${series}` instead of a full address, and the
    SAME template aimed at another scope composes another subject's value — which
    is how a foreign subject (another project's artifact) is resolved without
    core knowing what a project is. A template composes ONLY under a scope: with
    none, `${org}` is not a document address, `resolved` is false, and the caller
    refuses a half-composed value rather than emitting one that lost a segment.
- `core.Trunc(s)` caps display strings at 60 chars for `FieldChange` output. (Lives in `../bridge/internal/bridge/core`.)
- **Dependencies are not projectfile data.** The reserved `dependencies` field and its PURL encoding were removed from spec v1, core, and the npm/composer/pyproject bridges. A projectfile could only ever mirror the DIRECT dependencies of one ecosystem — never a peer, never a transitive — so it read as a complete manifest while being a lossy copy that a two-way sync then had to keep reconciling against the real manifest. `package.json`, `pyproject.toml`, and `composer.json` own their dependency sets outright and round-trip them as ordinary preserved content; an SBOM comes from the lockfile, where the whole graph actually lives.
- **Round-trip writes**: never call `os.WriteFile` on `package.json` /
    `CITATION.cff` / `pyproject.toml` / `composer.json` / `projectfile.*` /
    `CODEOWNERS` directly — go through the format package’s `Write` /
    `projectfile.Write` so round-trip semantics and schema-header injection
    are preserved. (The format-specific `Write` functions live in
    `../bridge`; `projectfile.Write` is core's.)
- **Base-write invariant**: every command that mutates and writes the projectfile MUST write the BASE document (no includes resolved), never the merged one. `set`/`add`/`del`/`scan` use `ReadBaseFromPath`; `convert` uses `ReadRawBaseFromPath`; `bridge` sync / derive / fill-required-fields read merged for mapper context but call `projectfile.ReconcileBase(basePF, preSync, postSync)` before writing so only the fields the operation actually changed land on disk.
    Extensions reconcile **by depth, not by top-level key**: a nested-form YAML
    document parks every namespace under one key (`org`), so comparing at that
    level meant one derive write copied the whole merged tree — every include’s
    CI tools included — into the base file. `changedSubtree` walks pre/post and
    lands only the differing leaves. Any new extension-shaped reconciler must
    keep that granularity, and a test for it must use the NESTED form: the flat
    `org.projectfile.x` key spelling cannot reproduce the bug.
- Reverse-DNS extension namespaces park ecosystem-specific fields under
    `pf.Extensions[<ns>]` so they round-trip without polluting native pf
    slots. The typed shapes of each namespace and their accessors live in
    `../bridge/internal/pfmodel`; core only owns the generic lookup primitives.
- Extension lookup goes through `projectfile.LookupExtension(doc, ns)` — never read `doc.Extensions[ns]` directly. The helper handles both encodings (flat key for YAML/JSON and quoted TOML, dotted TOML header that go-toml/v2 explodes into nested maps).
- Extension writes go through `projectfile.SetExtension(doc, ns, value)` — it prunes any pre-existing nested-map form before writing the flat key.

## Structured logging (`internal/genlog/`)

Every status line, decision trace, and warning the CLI emits goes through
`genlog`. Wraps `charm.land/log/v2`:

- Two streams: `Success` and `Plain` are RESULTS and go to stdout (`SetResultOutput`); everything else is trace on stderr (`SetOutput`).
- One colour decision: `Profile(w)` resolves `SetColor` (a `--colors` flag: `auto`/`always`/`never`), then `NO_COLOR`, `FORCE_COLOR`, `TERM=dumb` and the TTY check of THAT writer, from the environment only, never a terminal query. lipgloss v2 always renders full ANSI, so any styled string must be written through `Styled(w)`, which downsamples to that profile; a bare `fmt.Fprint` of a style leaks escapes into a pipe.
- `DumpDebug(w)` writes the buffered Debug lines regardless of Verbose, for a consumer's unexpected-error report.
- `Decision(field, value, source, override)` — per-field decision trace emitted by each bridge. Column-aligned for scanability.
- `Debug(msg, kv...)` / `DebugRow(field, value, source, override)` — Verbose-only traces (immediate under Verbose, ring-capped buffer otherwise, dumped by `FlushDebug` only under Verbose, dropped under Quiet). Levels carry OTEL severity numbers (`SeverityDebug/Info/Warn/Error`) and print as 5-column `DEBUG` / `INFO ` / `WARN ` / `ERROR` / `FATAL`.
- `Success(s)` — green checkmark line, shown ALWAYS, even under `Quiet` (completed-work confirmations).
- `Quiet` — suppresses Decision/Section/Plain/Info/Debug output. Warnings, errors and Success are NEVER suppressed. Both toggles are `atomic.Bool`s behind `SetQuiet`/`SetVerbose`, safe to read from concurrent fetch goroutines.
- `Verbose` — gates operational log lines (file detection, include resolution, lock acquisition), writes Debug straight through, and arms `FlushDebug`. Off by default; enabled by `--verbose` or `PF_CLI_VERBOSE=1`.

## File locking (`internal/pflock/`)

Concurrent `pf-cli` runs on the same projectfile are serialised with
`gofrs/flock`. `WithLock(pfPath, fn)` acquires `<pfPath>.lock`, waits up
to 5 seconds with 100ms retry interval, runs `fn`, then removes the lock
file. Used by the sync dispatcher and the write path. The lock is a kernel
`flock(2)`, released when its process dies, so a `.lock` file a killed run
leaves behind never blocks the next one.

## User config (`internal/userconfig/`)

Reads `$XDG_CONFIG_HOME/projectfile/cli.toml` for user-level defaults:

- `[identity]` — name, email (fallback for bridge RequiredFields prompts).
- `[generate.defaults]` — per-bridge path overrides and scaffold defaults.

Loaded lazily, cached for process lifetime. The `usersetup/` package
provides the interactive first-run wizard that writes this file.

## Public façade (`pkg/*`)

The `pkg/*` packages are zero-cost reexports of the `internal/*` implementations.
They exist so the three library consumers — `projectfile/cli`,
`projectfile/bridge`, `projectfile/ci` — reach core **only** through
its public API, never `internal/`. Each façade is a thin `surface.go` of type
aliases (`= internal.X`, carrying full method sets), value-aliased functions
(`var F = internal.F`, one implementation), and reexported constants. Curated
to real consumers — do NOT widen without one. **Mutable package vars cross as
setters** (`SetQuiet`/`SetVerbose`/`SetYAMLOutputSorted`/`SetIgnored`), never
value aliases — a `var X = internal.X` copies, so a consumer’s write would
not reach core.

| façade            | promotes                          | consumer uses it for                                                                                                                                                                                                |
| ----------------- | --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pkg/projectfile` | the document model                | read+write+model + `ReadOptions`/`IncludeFailLevel`/`FailOn*`/`SplitGitName` + generic extension primitives (`LookupExtension`/`SetExtension`/`HasExtension`/`ParseToggle`/`RoleMaintainer`). `projectfile.go` keeps the external read surface (`Read`/`DetectPath`/`Stack`/`Extension`) for `pf-ci`, and `ReadURL`, the include fetcher aimed at a whole published document (pf-bridge reads a foreign deploy unit’s owner). |
| `pkg/genlog`      | structured logging                | `Decision`/`Debug`/`DebugRow`/`Info`/`Warn`/`Error`/`Section`/`Plain`/`Success`/`FlushDebug`/`DumpDebug`/`Severity*` + `SetQuiet`/`SetVerbose`/`SetOutput`/`SetResultOutput`/`SetColor` + `Profile`/`Styled`/`Color*` (the cli + pf-bridge roots drive the toggles; a mutable var must cross as a setter, not a value alias) |
| `pkg/netfetch`    | HTTP timeout + retry              | `SetTimeout`/`Timeout` (a consumer's `--timeout`) + `SetAttempts`/`Attempts` (`--attempts`) + `Delay`/`Sleep` (a crossing with its own loop shares the backoff) + `NoBackoff` (a consumer's test drops the wait) + `Do` (every crossing) + `Requests`/`ResetRequests` (calls to `Do`, for a consumer's `--timing`)                              |
| `pkg/rawdoc`      | lossless round-trip primitives    | `OrderedJSON`/`YAMLNode`/`OrderedTOML` + constructors (bridge `Document.Rest`)                                                                                                                                      |
| `pkg/userconfig`  | XDG config                        | `Load`/`PathFor`/`IsPrivateHost` + `SetIgnored` + `Config`/`ExistingPath`/`Write` (cli setup wizard)                                                                                                                |
| `pkg/spdx`        | license text + expression helpers | `Text`/`Substitute`/`Split`/`StripException` (license + cff bridges) + `Status`/`WarmAll` (cli cache) + `SetEmbedded` (bridge registers the corpus)                                                                 |
| `pkg/selector`    | bubbletea v2 picker/fill           | `Run`/`Choices`/`Fill`/`FillField`/`MultiInput` (cli usersetup + bridge picker/scaffold)                                                                                                                            |
| `pkg/pflock`      | file lock                         | `WithLock`/`WithLockTimeout` (cli + bridge/forge write paths)                                                                                                                                                       |
| `pkg/fieldpath`   | dotted-path grammar               | `Parse`/`Path`/`Segment` (derive selectors) + `Resolve`/`Set`/`Add`/`Delete`/`Result`/`Pair`/`LookupDefault` (cli get/set/add/del) + `PriorityDefault`/`EntryPriority`                                              |
| `pkg/interp`      | `${…}` interpolation              | `Expand`/`ExpandChecked`/`ExpandFanOut`/`ExpandIn`/`ExpandFanOutIn`/`Unresolved`/`Marker`/`SpanMarker` — all three consumers compose declared templates through it                                                               |
| `pkg/mergepatch`  | RFC 7386 merge patch              | `Apply` — overlays a document subtree over a base (cli and pf-bridge expand each `org.projectfile.deploy` configuration over `default`) |

`pkg/projectfile` also grew a Phase 8 block (`WriteClean`, `ReadRaw*`,
`ReadFromPath*`, `FromMap`, `ResolveIncludesOnly`/`StripRedundant`/`SortIncludes`
for optimize, `AllHTTPIncludes`/`WarmInclude`/`XDGCacheDir` for cache,
`YAMLOutputSortedEnabled` getter) — the surface the `projectfile` CLI reads.

The bridge-owned typed shapes of `org.projectfile.*` extension namespaces
(citation, readme, forge, funding, codeowners, contributing, support,
security, release, conventions, ignores, vulnerabilities,
editors) and their accessors are NOT in this façade — they live in
`../bridge/internal/pfmodel`. Core-internal packages import each other
directly (no façade needed among siblings); a `pkg` façade and its `internal`
twin never cycle: façades only alias downward.

## i18n note

Per workspace AGENTS.md, user-facing strings ship in `es_CL` and `uk_UA`.
Scope split across the modules:

- **CLI messages** (status lines, errors, hints) live in the consumer modules
    (`cli`, `bridge`) and go through their `.container/.../locale/*.po` flow.
- **Generated file bodies** (README.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md,
    SECURITY.md, SUPPORT.md) localize off `org.projectfile.i18n.languages` —
    one document-level locale list, one `NAME.<lang>.md` variant per declared
    tag, backed by per-locale template files (`es`/`uk` ship embedded). The
    renderers and templates all live in `../bridge`; see
    [../bridge/AGENTS.md](../bridge/AGENTS.md). Core's part is
    `ExtractLocalizedStringForLang`, which resolves the reserved
    localized-string fields in the active render language.
- **LICENSE and FUNDING.yml stay canonical.** A licence's legal force lives in
    its canonical text; FUNDING.yml is machine-read by the forge, not prose.

## Build

Core is a pure library — no `package main`, no binary, no Docker image. The
`make` targets that matter here are the linters; the binary build/publish/install
targets live in `../cli` and `../bridge`, and the SPDX corpus fetch moved to
`../bridge` with the corpus itself.

```sh
make help            # categorised list of every target (always up to date)
make lint            # golangci-lint + gosec + shellcheck + markdownlint + textlint
make format          # gofmt + golangci-fmt + markdownlint-fix + textlint-fix
```

For quick correctness checks during iteration, prefer per-package
`go vet ./internal/<pkg>` over the full `make lint` (the latter spawns many
parallel compiles and saturates CPU). `go build ./...` + `go test ./...` from
this directory are the canonical smoke checks.

**In a worktree, export `GOWORK=off`.** `projectfile/go.work` (untracked) lists
the four module ROOTS — `./core`, not a worktree under the root `.worktrees/` — so every Go
command run from a worktree fails with `directory prefix . does not contain
modules listed in go.work` before it compiles anything. `make syntax-is-ok`
inherits this and reports `go-vet 🗙 failed` on code that vets clean, which reads
exactly like a real breakage. The other gates are unaffected: they do not invoke
the Go toolchain with a package pattern.

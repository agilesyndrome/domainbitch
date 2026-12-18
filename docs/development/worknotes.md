# domainbitch v1 — Worknotes

Plan document: `docs/development/domainbitch-v1.md`

Usage: when completing a story, tick its box in both this file and the plan document, then add a dated note below with what was done and any deviations.

## Progress Log

- 2026-12-18 — Plan created (refactor skill). Greenfield; no prior code. Clarified decisions: interactive prompt + `--yes`, env-only credentials, full GoReleaser matrix, verbatim pricing.
- 2026-12-18 — Release engineering changed per user: Makefile is the only pipeline; `gh auth token` feeds GoReleaser for the upload; **no CI on GitHub Actions or any server** — workflow files deleted, Epic 8 rewritten (E8S2 is now the Makefile story, E9S4 lint runs via `make check`).
- 2026-12-18 — **Epics 1–4 complete.** Skeleton + global `--json`/`--verbose` + dual-mode renderer; `pkg/dns` (NS/MX/A over injectable resolver, sequential, partial-failure tolerant); `pkg/whois` (RFC 3912 client, IANA bootstrap referrals with hop cap, fixture-driven parser, conservative availability signals); `pkg/domain` (PSL parts, verdict matrix that never guesses, aggregate `Query`). Evidence: `go test ./...` green incl. golden JSON contracts (`cmd/testdata/query_golden.json`, `internal/cli/testdata/query_golden.json`).
- 2026-12-18 — **Epics 5–7 complete.** `registrar.Registrar` + registry with documented DryRun contract; `internal/testutil.AssertNoMutation`/`MutationGuard`; Cloudflare plugin (env auth, verbatim pricing, retry/backoff, typed errors, purchase with dry-run short-circuit). Safety regression `TestPurchaseDryRunSafetyIsEnforced` runs the real CLI against a transport that fails the test on any non-GET. Prompt flows tested: decline / accept / `--yes` / `--dry-run`.
- 2026-12-18 — **Epic 8 complete.** `.goreleaser.yaml` (v2, 6 GOOS/GOARCH targets, `homebrew_casks` disabled — `brews` is deprecated as of GoReleaser 2.18), Makefile pipeline (`build/test/vet/lint/check/snapshot/verify/release/clean`), `make release VERSION=v1.2.3|patch|minor|major` = bump → annotated tag → push → `goreleaser release --clean` with `GITHUB_TOKEN` from `gh auth token`. `TestNoCIConfigurationAnywhere` proves no CI config exists. `goreleaser check` passes; `goreleaser build --snapshot` built all 6 targets (38s).
- 2026-12-18 — **Epics 9–10 complete.** See ledgers below.

- 2026-12-18 — Cloudflare 404 (code 10000) on registrar check: stale binary. The installed `dist/domainbitch_linux_amd64_v1/domainbitch` predated the `/registrar/domain-check` endpoint fix and still called the removed `GET /accounts/{id}/registrar/domains/{domain}/availability`. Rebuilt (`go build -trimpath` + `make build`); verified live: query returns the authoritative result (`domain_unavailable`), purchase dry-run refuses correctly.

## Findings Ledgers

### Cleanup ledger (Epic 9)
- Dead code: removed unused `dns.SignalNone` constant (sweep via grep over all exported symbols).
- AI slop: caught and removed during development — unused `trimSpaceMsg` helper, hand-rolled `contains`/`joinStrings` (replaced with `strings.Contains`/`strings.Join`), a phantom type pair in an early render draft, a hand-rolled byte reader in test helpers. Final grep: zero TODO/FIXME/DEBUG markers.
- Complexity: AST budget test (`TestFunctionSizeBudget`, 80 lines/function over all production files) passes. No legacy fallbacks exist; the only `shortcut:` comments (Cloudflare field mapping, minimal registration body) carry `, upgrade when` clauses, enforced by `TestShortcutCommentsCarryUpgradePath`.
- Linting: `golangci-lint run` (v2, staticcheck/errcheck/unused/misspell + defaults) → **0 issues**. errcheck excludes `fmt.Fprint*` for the best-effort pretty renderer only; JSON paths check write errors.

### Security ledger (Epic 10)
- govulncheck on go1.27.1 initially reported **14 stdlib vulnerabilities** (net/http, net/http2, crypto/tls, crypto/x509, net/textproto, encoding/json — ranked critical-to-low by govulncheck order above) plus 5 uncalled in imports. **Remediation: upgraded the pinned toolchain to go1.27.5** (`.tool-versions`), which fixes all of them. Re-scan: **"No vulnerabilities found."**
- E10S2 redaction: `TestTokenNeverLeaksIntoOutput` proves the Cloudflare token never appears in query/purchase output or errors, even with the env var set; HTTP failure errors carry status + Cloudflare's message only, never headers.
- Hostname validation runs before any lookup (`domain.DomainParts` gate in both commands) — untrusted CLI input never reaches resolvers, whois servers or API paths unchecked. Medium/low findings: none beyond the above; no remaining accepted risks.

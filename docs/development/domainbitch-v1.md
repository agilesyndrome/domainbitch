# domainbitch v1 — Domain Research & Purchasing CLI + SDK

Worknotes file: `docs/development/worknotes.md`

## General Overview of Changes

domainbitch is a greenfield Go application delivered as two products in one module: a beautiful CLI (`domainbitch query easleyowl.ca`, `domainbitch purchase easleyowl.ca --dry-run`) and an importable Go SDK under `pkg/` exposing the same features (whois, DNS NS/MX/A lookups, domain availability inference, registrar purchases). The CLI is a thin rendering layer over the SDK — no business logic lives in `cmd/`.

Third-party registrar services are abstracted behind a `registrar.Registrar` interface with a plugin registry; Cloudflare is the first plugin, and future registrars (Namecheap, Porkbun, …) are new packages that self-register with zero changes to core code. Every command carries `--json` and `--verbose`. Releases ship via GoReleaser (linux/darwin/windows × amd64/arm64, checksums, ldflags version stamping). Purchasing is safety-first: `--dry-run` is contractually guaranteed to make zero mutating HTTP calls, and real purchases require an interactive confirmation or `--yes`.

## Architectural changes from existing code

The repository is empty (only `.git/` and `PLAN.md`), so there is no existing architecture — this plan *establishes* one. From most to least structural:

- Establishes the whole module: `main.go` (stub) → `cmd/` (cobra commands, rendering only) → `internal/cli/` (pretty/JSON renderer) → `pkg/` (the SDK: `whois`, `dns`, `domain`, `registrar`, `registrar/cloudflare`).
- Establishes the plugin pattern: `registrar.Registrar` interface + global registry (`Register`/`Get`/`List`), Cloudflare self-registers; dry-run safety is enforced by a shared contract helper, not by plugin goodwill alone.
- Establishes the I/O seam pattern: every network boundary (DNS resolver, whois dialer, Cloudflare HTTP) is a small injectable interface so all unit tests run on mock fixtures with no live network.
- Establishes output contracts: one `QueryResult`/`PurchaseResult` shape per feature; `--json` emits that shape verbatim, `--verbose` adds raw payloads, pretty mode renders it with lipgloss.
- Establishes release engineering — all local: `.goreleaser.yaml` full matrix driven by a Makefile (`make release VERSION=…` handles bump → tag → push → publish), with `gh` supplying the upload token. No CI server or workflow files exist anywhere.

## Upcoming challenges

- **Whois is a mess.** Every TLD/registry answers differently; the parser starts with known keys + an attributes bag + IANA referral bootstrap, and will be maintained forever. `.ca` (CIRA) is the explicit first-class test case.
- **Whois rate limits.** CIRA and others throttle; lookups are sequential per run with small backoff. Aggressive parallel `query` would get us blocked.
- **Cloudflare Registrar TLD coverage.** Their registrar is transfer-heavy; many TLDs cannot be newly registered. `Check()` must report exactly what the API says (unsupported TLD → not purchasable with reason), never assume.
- **Proving dry-run safety.** "Trust me" is not acceptable for a command that spends money. The mock-transport mutation-assertion helper is mandatory in every purchase-path test.
- **Reserved/premium domains.** Registries hold domains for advanced purchase; the verdict vocabulary (`Available/Registered/Reserved/Premium/Unknown`) must never guess — inconclusive data is `Unknown`, not `Available`.
- **PSL freshness.** New TLDs appear constantly; the public suffix list snapshot is vendored and must be refreshed on release, not hand-maintained.

## Impact to existing users

- None yet — greenfield, pre-release. This is v1.
- Post-v1 contract for future users: the `--json` output shape per command is a compatibility surface (additive changes only); `pkg/` is the semver-guarded SDK surface; anything in `internal/` may change freely.
- Env-only credential model means CI/users configure `CLOUDFLARE_API_TOKEN` (+ `CLOUDFLARE_ACCOUNT_ID`); no config file to migrate later without a deprecation cycle.

## Requested Change

> Create an application in golang, using goreleaser for my domain management. CLI tooling, along with a golang sdk I can plug into other apps for the same features. (a) Whois (b) DNS NS, MX, A record search (think replicating the concept of dig and whois at this point). Then a registrar service like purchase, canPurchase, and our first registrar plugin being the Cloudflare API. We'll integrate other registrar APIs later, so make sure we abstract that 3rd party service into a well mannered application. -- Generate a plan to do this first, make no code. Ideally, I'll do things like domainbitch query easleyowl.ca - and you'll research it, advertise if it's freely purchaseable (not reserved for advanced purchase), etc. And also let me do domainbitch purchase easleyowl.ca - including a --dry-run flag for testing purchases (be very very careful you don't actually add the domain to a cart which would prevent a not dry-run flag from actually running. . Have fun, make sure the output is beautiful, and always include a --json and --verbose flag in your work .. again, make me a plan first

Clarified decisions (user-confirmed): interactive confirmation prompt with `--yes` bypass; env-only credentials; GoReleaser full matrix (Homebrew config present but disabled until a tap repo exists); prices rendered verbatim (amount + currency as the API reports).

Addendum (user, second message): Include a Makefile for build, release, etc. Use `gh` command for uploading release. Do not include ANY ci on github actions or any CI server. all will be done locally. release command should handle version tagging bumping publishing, etc. Push everything into goreleaser whenever possible, use makefile to setup the goreleaser commands from there.

# Work

Sizes assume a junior developer. No story exceeds Medium; anything bigger was split. Tests are unit tests only (mock transports/dialers/resolvers + fixture files), authored at epic boundaries.

## Epic 1 — Skeleton & CLI Foundation

  - [x] (XS): Bootstrap Go module and repo layout
    Create `go.mod` (`github.com/agilesyndrome/domainbitch`), `main.go` calling `cmd.Execute()`, and the directory skeleton from `PLAN.md` (`cmd/`, `internal/cli/`, `pkg/{whois,dns,domain,registrar,registrar/cloudflare}`, `docs/development/`).
    Acceptance Criteria
      - `go build ./...` and `go vet ./...` succeed on the empty skeleton.
      - A unit test asserts `cmd.Execute()` with args `["--help"]` returns without error and prints usage.
  - [x] (S): Root command with global `--json` and `--verbose` flags
    Cobra root command; persistent `--json` (bool) and `--verbose` (bool) flags bound to a shared options struct passed to renderers. Unknown command → helpful error, exit code 1.
    Acceptance Criteria
      - Unit test: root command exposes `--json` and `--verbose`, both defaulting to false.
      - Unit test: unknown subcommand produces an error containing the command name.
      - Unit test: options struct defaults propagate to a fake renderer.
  - [x] (S): Dual-mode output renderer (`internal/cli`)
    Pure rendering package: `Render(result, opts)` writes pretty (lipgloss) or stable JSON (camelCase keys) to an `io.Writer`. No I/O, no cobra imports — fully unit-testable.
    Acceptance Criteria
      - Unit test: given a sample result struct, `--json` output unmarshals to the expected map (golden fixture file).
      - Unit test: pretty output for the same struct is non-empty, contains the domain name, and contains no ANSI codes when writer is not a TTY.
      - Unit test: renderer never mutates the input struct.
  - [x] (XS): `version` command with ldflags stamping
    Prints `domainbitch version <v>` where `v` defaults to `dev` and is stamped by GoReleaser ldflags. `--json` emits `{"version":"..."}`.
    Acceptance Criteria
      - Unit test: default version is `dev`; setting the package var changes output.
      - Unit test: `--json` emits valid JSON with a `version` key.
  - [x] (XS): Epic 1 boundary tests
    Consolidated pass over Epic 1 units: flag plumbing end-to-end through a fake renderer, JSON contract golden files.
    Acceptance Criteria
      - All Epic 1 tests green in one `go test ./cmd/... ./internal/cli/...` run with no network or filesystem writes (fixtures read-only).

- [x] E1S1:
- [x] E1S2:
- [x] E1S3:
- [x] E1S4:
- [x] E1S5:

## Epic 2 — DNS Package + `query` (DNS mode)

  - [x] (S): Resolver seam and record types (`pkg/dns`)
    Small interface (`LookupNS/LookupMX/LookupA(ctx, domain)`) wrapping `*net.Resolver` so tests inject mocks. JSON-serializable result structs that keep the raw record values for `--verbose`.
    Acceptance Criteria
      - Unit test: mock resolver fixtures marshal to the expected JSON keys (`ns`, `mx`, `a`, each with `records` arrays).
      - Unit test: a nil/failed resolver call returns a wrapped error, never a panic.
  - [x] (S): Lookup orchestration
    `Query(ctx, domain)` runs all three record types; per-lookup context timeout; missing record type → empty slice + no error (partial failure tolerated, failures collected).
    Acceptance Criteria
      - Unit test: missing MX yields empty slice, no error, and NS/A still populated.
      - Unit test: cancelled context returns a wrapped error naming the failed lookup type.
      - Unit test: all three lookups execute (mock call-count assertion), sequentially.
  - [x] (S): `query` command, DNS-only mode
    `domainbitch query <domain>` renders a DNS table (pretty) or the JSON contract; `--verbose` includes all record details including empty sets with explicit "none" markers.
    Acceptance Criteria
      - Unit test: with mock resolver injected, command JSON output matches golden fixture.
      - Unit test: NXDOMAIN-like resolver error renders a "no records / lookup failed" status line and exits 0 (data display is not a command failure).
  - [x] (XS): Epic 2 boundary tests
    Table tests across the dns package against fixture files; CLI golden-file tests.
    Acceptance Criteria
      - `go test ./pkg/dns/...` green with fixtures only; no dial-out in any test (grep-verified in test itself via injected mocks).

- [x] E2S1:
- [x] E2S2:
- [x] E2S3:
- [x] E2S4:

## Epic 3 — Whois Package

  - [x] (S): Dialer seam + raw whois client (`pkg/whois`)
    `Dialer` interface (connect host:port, write `query\r\n`, read-until-close with timeout) wrapping `net.Dial`; raw response text returned untouched and retained for `--verbose`.
    Acceptance Criteria
      - Unit test: mock dialer fixture → client returns exact response bytes as string.
      - Unit test: dial error and read-timeout paths return typed errors.
  - [x] (M): IANA bootstrap + referral following
    Unknown TLD → query `whois.iana.org`, parse `ReferralServer` / `whois:` fields, re-query the authoritative server. Max 2 hops, loop guard on repeated servers.
    Acceptance Criteria
      - Unit test: fixture response with `ReferralServer:` triggers exactly one follow-up query to the mocked server, merged result returned.
      - Unit test: hop limit exceeded returns partial result with an explanatory field, no infinite loop.
      - Unit test: response without referral makes exactly one query.
  - [x] (M): Whois response parser
    Known keys (registrar, creation/expiry dates, name servers, status, referral server) extracted case/whitespace-tolerantly into typed fields; every other `key: value` line lands in an `Attributes` bag; raw text kept. Fixture-driven: typical gTLD, CIRA `.ca` style, "not found", empty response.
    Acceptance Criteria
      - Unit test: each fixture file parses to expected typed fields (golden assertions).
      - Unit test: unrecognized lines appear in `Attributes` with normalized keys.
      - Unit test: empty/blank response yields a zero-value parsed result, no error.
  - [x] (S): Availability signal extraction
    Pattern set over the raw whois text (`no match`, `not found`, `available`, `status: free`, …) → `SignalAvailable` / `SignalRegistered` / `SignalUnknown`. Conservative: ambiguity → Unknown.
    Acceptance Criteria
      - Unit test: table test over fixture strings maps each to the expected signal.
      - Unit test: empty response maps to `SignalUnknown`.
  - [x] (XS): Epic 3 boundary tests
    Client → referral → parser → signal pipeline over fixtures with fully mocked dialer; `.ca` fixture is mandatory.
    Acceptance Criteria
      - Pipeline test: `.ca` fixture flows IANA → CIRA-style mock → parsed summary with expected name servers and status.
      - No test opens a real socket (mock dialer only).

- [x] E3S1:
- [x] E3S2:
- [x] E3S3:
- [x] E3S4:
- [x] E3S5:

## Epic 4 — Domain Package + Full `query`

  - [x] (S): Public Suffix extraction (`pkg/domain`)
    Embedded PSL (vendored snapshot via a PSL dependency); `DomainParts(input)` → SLD / TLD / eTLD+1 + hostname validation.
    Acceptance Criteria
      - Unit test table: `easleyowl.ca`, `www.example.co.uk`, bare TLD, invalid hostname → expected parts or validation error.
      - Unit test: uppercase/mixed-case input normalizes to lowercase.
  - [x] (M): Verdict inference engine
    Combines DNS result, whois signal, optional registrar availability into `Verdict{Available, Registered, Reserved, Premium, Unknown}` plus a reasons list citing the evidence. Conflicting evidence → `Unknown` with reasons, never a guess.
    Acceptance Criteria
      - Unit test combination matrix: records+registered-signal → Registered; no-records+notfound → Available; conflict → Unknown with both reasons listed.
      - Unit test: registrar reports Reserved → verdict Reserved regardless of whois/DNS.
      - Unit test: verdict JSON serializes `verdict` + `reasons` keys.
  - [x] (S): SDK aggregate `Query(ctx, domain)`
    Runs DNS + whois (+ registrar Check when one is registered), assembles `QueryResult` (parts, dns, whois summary, verdict, purchasability). Partial failures degrade to Unknown and are retained, not fatal.
    Acceptance Criteria
      - Unit test with all mocks: result fields populated from each mock.
      - Unit test: whois error present → verdict Unknown, error retained in result, no panic.
      - Unit test: no registrar registered → purchasability section is "not configured", no error.
  - [x] (S): `query` full rendering
    Verdict banner, whois summary block, DNS table, reserved/premium callouts; `--verbose` appends raw whois text and full record detail; `--json` emits the complete contract.
    Acceptance Criteria
      - Unit test: golden JSON fixture for a fully-mocked query matches exactly.
      - Unit test: `--verbose` output contains the raw whois fixture text; default output does not.
      - Unit test: Reserved verdict renders a distinct warning line.
  - [x] (XS): Epic 4 boundary tests
    End-to-end `query` command test with all seams mocked; PSL table tests.
    Acceptance Criteria
      - Full-pipeline test green on fixtures only; JSON contract stable against golden file.

- [x] E4S1:
- [x] E4S2:
- [x] E4S3:
- [x] E4S4:
- [x] E4S5:

## Epic 5 — Registrar Abstraction & Registry

  - [x] (S): `Registrar` interface + types (`pkg/registrar`)
    `Registrar{Name() string; Check(ctx, domains []string) ([]Availability, error); Purchase(ctx, domain string, opts PurchaseOptions) (PurchaseResult, error)}`; `Availability{Purchasable, Price{Amount, Currency}, Premium, Reserved, Message}` (currency verbatim); `PurchaseOptions{DryRun bool}`; `PurchaseResult` incl. order reference and what was charged.
    Acceptance Criteria
      - Unit test: compile-time interface assertion; a fake registrar satisfies it.
      - Unit test: `Price` round-trips currency string verbatim (no normalization/conversion).
  - [x] (S): Plugin registry
    Global `Register(r)` / `Get(name)` / `List()`; duplicate name registration returns an error; unknown name returns an actionable error listing available registrars.
    Acceptance Criteria
      - Unit test: register→get roundtrip returns the same instance.
      - Unit test: duplicate registration returns an error naming the registrar.
      - Unit test: `Get("nope")` error message lists registered names.
  - [x] (S): Dry-run contract + `AssertNoMutation` test helper
    Documented contract: with `DryRun=true`, `Purchase` must make zero mutating HTTP calls (no POST/PUT/DELETE/PATCH) — validation and pricing reads only. Shared test helper wraps an `http.RoundTripper` and fails the test on any mutating method.
    Acceptance Criteria
      - Unit test: helper fails when a mock transport sees a POST.
      - Unit test: helper passes GET-only traffic.
      - Unit test: contract doc sentence present on the interface (`// DryRun contract:` grep-able).
  - [x] (XS): Epic 5 boundary tests
    Registry + helper integration: a fake registrar exercising the full lifecycle.
    Acceptance Criteria
      - Lifecycle test: Check → Purchase(dry-run) → Purchase(real) against a fake registrar records the exact expected call sequence.

- [x] E5S1:
- [x] E5S2:
- [x] E5S3:
- [x] E5S4:

## Epic 6 — Cloudflare Plugin: Check

  - [x] (S): API client skeleton (`pkg/registrar/cloudflare`)
    Base URL, `CLOUDFLARE_API_TOKEN` + `CLOUDFLARE_ACCOUNT_ID` from env only; injectable `http.RoundTripper`; Bearer auth header; `ErrNotConfigured` when env missing.
    Acceptance Criteria
      - Unit test: outgoing request carries the Bearer token and account id.
      - Unit test: unset env → `ErrNotConfigured` before any HTTP call (transport call-count = 0).
  - [x] (M): `Check()` → `Availability` mapping
    Map Cloudflare availability/price responses to `Availability` — price and currency verbatim; premium/reserved flags carried through; unsupported TLD → `Purchasable=false` with the API's reason. Batch input maps 1:1 to output order.
    Acceptance Criteria
      - Unit test fixtures (mock transport): available / available-premium / registered / unsupported-TLD / API error each map to the expected `Availability`.
      - Unit test: output slice order matches input domain order.
      - Unit test: API error body surfaces as a typed error including the Cloudflare error code.
  - [x] (S): Retry/backoff and error taxonomy
    Retry on 429/5xx: max 2 retries, small backoff; then typed error. 4xx (non-429) → no retry, typed auth/validation errors for user-friendly CLI messages.
    Acceptance Criteria
      - Unit test: 429-then-200 succeeds with exactly 2 transport calls.
      - Unit test: persistent 429 fails after cap (3 calls) with a rate-limit-typed error.
      - Unit test: 403 → no retry (1 call) with auth-typed error.
  - [x] (S): `query` integration
    When a registrar is registered and configured, `query` appends the purchasability section (price line, premium/reserved callouts); otherwise a graceful "registrar not configured — run with --verbose for hints" note. Exit code unaffected.
    Acceptance Criteria
      - Unit test: query with mock registrar renders a price line with the verbatim currency.
      - Unit test: query without registrar renders the note; exit code stays 0.
      - Unit test: registrar Check error degrades to Unknown purchasability + note, never crashes the command.
  - [x] (XS): Epic 6 boundary tests
    Cloudflare package fixture suite + query integration goldens.
    Acceptance Criteria
      - All fixtures green via mock transports; zero real network (helper asserts transport injection).

- [x] E6S1:
- [x] E6S2:
- [x] E6S3:
- [x] E6S4:
- [x] E6S5:

## Epic 7 — Cloudflare Plugin: Purchase + `purchase` Command

  - [x] (M): `Purchase()` with dry-run short-circuit
    `DryRun=true` → availability + pricing reads only (GET), returns a plan (domain, registrar, price verbatim, what a real run would do); real run → order creation (POST) → `PurchaseResult` with order reference. Tests use `AssertNoMutation`.
    Acceptance Criteria
      - Unit test: dry-run against mock transport asserts **zero** non-GET calls and returns the plan struct.
      - Unit test: real run mock returns order id; result carries it.
      - Unit test: order API error maps to a typed error including Cloudflare's message.
      - Unit test: purchase of a non-purchasable domain (per Check result) short-circuits with no POST.
  - [x] (S): `purchase` command + confirmation gate
    Flags: `--dry-run`, `--yes`, `--registrar` (default: sole registered registrar). Real run: interactive `Purchase <domain> for <price>? [y/N]` prompt unless `--yes`; `--dry-run` never prompts; prompt decline → exit 0 with "aborted — nothing was purchased".
    Acceptance Criteria
      - Unit test: scripted stdin "n" aborts with aborted message, exit 0, no registrar Purchase call.
      - Unit test: stdin "y" proceeds and calls Purchase with `DryRun=false`.
      - Unit test: `--yes` bypasses the prompt entirely.
      - Unit test: `--dry-run` calls Purchase with `DryRun=true` and never prompts.
  - [x] (S): Purchase output + failure handling
    Dry-run output leads with `DRY RUN — no purchase was made`; success shows order details; unconfigured/unknown registrar exits non-zero with setup guidance; `--json` contract for all three outcomes.
    Acceptance Criteria
      - Unit test: dry-run JSON golden contains `"dryRun": true` and the plan fields, no order id.
      - Unit test: success JSON golden contains order reference.
      - Unit test: unconfigured registrar → exit code 1, message names the missing env vars.
  - [x] (XS): Epic 7 boundary tests — safety regression
    End-to-end CLI test (mock registrar) proving the dry-run path triggers no mutating calls, plus prompt-flow matrix.
    Acceptance Criteria
      - Safety test: `purchase d.tld --dry-run --json` through the real command with a mutation-asserting transport passes (0 mutations).
      - Prompt matrix test: {prompt-decline, prompt-accept, --yes, --dry-run} each produce the documented outcome.

- [x] E7S1:
- [x] E7S2:
- [x] E7S3:
- [x] E7S4:

## Epic 8 — Release Engineering (fully local; gh-powered GoReleaser; no CI)

  - [x] (S): GoReleaser configuration
    `.goreleaser.yaml`: linux/darwin/windows × amd64/arm64, archives + checksums, ldflags version stamping, snapshot mode; Homebrew section present but disabled until a tap repo exists. Publishing happens locally via `goreleaser release`.
    Acceptance Criteria
      - Unit test parses `.goreleaser.yaml` and asserts all 6 GOOS/GOARCH pairs present and the version ldflag is configured.
      - Unit test asserts `builds.main` points at the module root.
  - [x] (S): Makefile as the only pipeline
    Targets: `build`, `test`, `vet`, `lint`, `check`, `snapshot`, `verify`, `release`, `clean`. `make release VERSION=v1.2.3|patch|minor|major` does version bump → annotated tag → push → `goreleaser release --clean`, with `GITHUB_TOKEN` sourced from `gh auth token` so `gh` powers the upload. Explicitly no GitHub Actions, no CI server, no workflow files anywhere.
    Acceptance Criteria
      - Unit test parses the Makefile and asserts the `release` target exists and drives `goreleaser release` with `GITHUB_TOKEN` from `gh auth token`, plus that `__next-tag` handles `vX.Y.Z`, `patch`, `minor` and `major`.
      - Unit test asserts the repo contains no CI configuration: no `.github/` directory and none of `.gitlab-ci.yml`, `Jenkinsfile`, `.circleci/`, `azure-pipelines.yml`, `.drone.yml`.
  - [x] (S): README
    Install, env-var setup (`CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`), `query`/`purchase --dry-run` examples with sample output, SDK import snippet, safety notes on dry-run, and local release instructions (`make release`), stating that there is no CI.
    Acceptance Criteria
      - Unit test asserts README contains: install section, both env var names, `--dry-run` example, `--json` mention, SDK import snippet with the module path, and a `make release` mention.
  - [x] (XS): Epic 8 boundary tests
    The config/doc tests above run as part of the offline suite.
    Acceptance Criteria
      - `go test ./...` includes release-config tests and passes without network access.

- [x] E8S1:
- [x] E8S2:
- [x] E8S3:
- [x] E8S4:

## Epic 9 — Cleanup Pass

  - [x] (S): Dead code sweep
    Find unexported-but-unused helpers, unreferenced exported symbols in `pkg/`, unused fixture files; remove with a written list in worknotes.
    Acceptance Criteria
      - Lint/staticcheck config with `unused` enabled passes (`golangci-lint run` exits 0) at epic end.
      - Worknotes lists every removed symbol (or states "none found").
  - [x] (S): AI-slop pass
    Remove redundant restating-the-code comments, needless interfaces with one implementation outside the registry seam, copy-paste duplication between render paths.
    Acceptance Criteria
      - Grep test: zero comments matching `// \w+ returns the \w+`-style restating patterns flagged in the sweep script; review checklist recorded in worknotes.
      - All tests still green after removals (no behavior change).
  - [x] (S): Complexity reduction + legacy fallback removal
    Split/simplify functions >50 lines or deeply nested; remove legacy fallbacks unless explicitly required as temporary bridges (any survivor carries a `shortcut: <limit>, <when to upgrade>` comment).
    Acceptance Criteria
      - Table-driven test (or lint rule config) enforcing the documented function-size budget passes.
      - Grep test: every `shortcut:` comment includes a `when to upgrade` clause.
  - [x] (S): Linting enablement
    `golangci-lint` config (govet, staticcheck, errcheck, unused, misspell); fix all findings; `make lint` and `make check` run it locally — there is no CI server.
    Acceptance Criteria
      - `golangci-lint run` exits 0 on the whole module.
      - Unit test asserts the Makefile `check` target depends on `vet`, `test` and `lint`.

- [x] E9S1:
- [x] E9S2:
- [x] E9S3:
- [x] E9S4:

## Epic 10 — Security Pass

  - [x] (S): Vulnerability review
    Run govulncheck; manual review of trust boundaries: token handling (env → client), output redaction, whois/CLI input as hostname (never shell-interpolated), TLS enforced on all registrar HTTP. Produce a ranked list (critical → low) in worknotes.
    Acceptance Criteria
      - govulncheck run recorded in worknotes with the ranked finding list.
      - Unit test: hostname inputs are validated before use (invalid hostnames rejected before any lookup).
  - [x] (S): Fix critical & high findings
    Known candidate: credential redaction — token/account id must never appear in `--verbose` output, pretty output, or JSON errors.
    Acceptance Criteria
      - Unit test: with a token env var set, verbose + JSON output of every command path contains zero occurrences of the token string.
      - Unit test: error messages wrapping HTTP failures exclude Authorization headers.
  - [x] (XS): Medium/low review
    Assess medium findings against real exposure (fix if user-facing); document low findings as accepted-risk callouts in worknotes.
    Acceptance Criteria
      - Worknotes records a verdict (fixed / accepted with rationale) for every medium and low finding from E10S1's list.

- [x] E10S1:
- [x] E10S2:
- [x] E10S3:

# Notes for Developers

## Code Quality Requirements

- The SDK is the product: all logic in `pkg/`, rendering in `internal/cli/`, wiring in `cmd/`. `cmd/` must contain no business logic and no HTTP calls.
- Every network boundary is a small injectable interface (resolver, dialer, round-tripper) — this is what makes the whole test suite live-network-free.
- Files are named for their responsibility; one concern per file (`client.go`, `parser.go`, `verdict.go`).
- Comment the *why* only; the dry-run contract and every `shortcut:` limit must be commented at the interface/function they govern.
- Keep dependencies minimal: cobra, lipgloss, one PSL source. Anything else needs a written justification in the PR.

## Testing Requirements

- Unit tests only. Mock transports, mock dialers, mock resolvers, fixture files under `testdata/`. No live network, no real DNS, no real whois, no real Cloudflare — ever — in tests.
- Tests are authored and reviewed at **epic boundaries**; do not block mid-epic on test polish.
- Every acceptance criterion above maps to at least one named test.
- Purchase-path tests must use `AssertNoMutation`; a purchase PR without a mutation-assertion test is rejected.
- Golden fixtures (JSON contracts) are checked into `testdata/` and are the compatibility guard for `--json` output.

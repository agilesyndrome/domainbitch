# domainbitch — Plan

Go CLI + SDK for domain research (whois, DNS) and registrar purchasing, with a pluggable registrar interface (Cloudflare first). Shipped via GoReleaser.

## Golden rules

- Every command: `--json` and `--verbose` flags, always.
- `purchase` never touches a real cart without explicit intent; `--dry-run` is the safe default path for testing.
- The SDK (`domainbitch/pkg/...`) is the real implementation; the CLI is a thin, pretty printer on top. No logic in `cmd/`.

## Layout

```
domainbitch/
├── main.go                     # tiny: calls cmd.Execute()
├── cmd/                        # cobra commands (query, purchase, version)
│   ├── root.go                 # global flags: --json, --verbose, --config
│   ├── query.go
│   └── purchase.go
├── internal/cli/               # output rendering only (pretty + JSON)
├── pkg/                        # THE SDK — public, importable, stable
│   ├── whois/                  # RFC 3912 client + parser
│   ├── dns/                    # NS, MX, A lookups
│   ├── domain/                 # tld extraction, availability inference
│   ├── registrar/              # Registrar interface + registry (the abstraction)
│   └── registrar/cloudflare/   # first plugin: Cloudflare Registrar API
├── .goreleaser.yaml
├── go.mod                      # module github.com/agilesyndrome/domainbitch
└── README.md
```

## 1. DNS package (`pkg/dns`)

- Thin wrappers over `net.Resolver` (stdlib — no dependency): `LookupNS`, `LookupMX`, `LookupA`.
- Each returns a typed result + the raw records, so `--verbose` can show them and `--json` can serialize them.
- Custom resolver support via `*net.Resolver` injection (lets tests hit a mock and power users point at 1.1.1.1).

## 2. Whois package (`pkg/whois`)

- Raw client: dial `:43`, send query, read until close (RFC 3912). Handle referral (`ReferralServer:` in the response) by re-querying the authoritative server — this is how you get real data for `.ca` etc.
- Parser: tolerate the mess that is whois output. Start with a small set of well-known keys (Registrar, CreationDate, ExpiryDate, NameServers, Status, ReferralServer) and an `Attributes map[string]string` bag for everything else. `--verbose` dumps the raw response.
- No whois-server list dependency yet: use IANA bootstrap (`whois.iana.org` → referral) for TLD→server mapping. It's one extra round trip and zero maintenance.

## 3. Domain package (`pkg/domain`)

- TLD/eTLD extraction via an embedded Public Suffix List (single small dep or vendored snapshot).
- **Availability inference** — the heart of `query`:
  - DNS records exist → registered.
  - Whois "No match / not found / AVAILABLE / status: free" patterns → available.
  - Whois returns a full record → registered.
  - Cloudflare `canPurchase` check (see §4) → purchasable through us and price.
- Registry premium/reserved status surfaced when the registrar reports it ("available but premium priced $X" / "reserved — advanced purchase only"). Never guess; label it "unknown" when data is inconclusive.

## 4. Registrar abstraction (`pkg/registrar`)

```go
type Registrar interface {
    Name() string
    Check(ctx, domains []string) ([]Availability, error)   // price, premium, reserved, purchasable
    Purchase(ctx, domain string, opts PurchaseOptions) (PurchaseResult, error)
}
```

- Global `Register(registrar.Registrar)` + `Get(name)` — the plugin pattern. Cloudflare self-registers via init or explicit import; later registrars are just new packages.
- PurchaseOptions: `DryRun bool` (+ billing contact later).
- **Dry-run contract**: `Purchase` with DryRun does a full validation and pricing call and stops — it must never create a server-side cart or order. Cloudflare's API is call-per-order (no persistent cart), but the contract is enforced in the interface docs and the plugin: dry-run path is code-audited to make zero mutating HTTP calls.

## 5. Cloudflare plugin (`pkg/registrar/cloudflare`)

- API: `registrar/domains/{name}` availability+price, and domain registration endpoints.
- Config: `CLOUDFLARE_API_TOKEN` env or `--config` file (token, account id). No token → registrar features report "not configured" and degrade gracefully; query still works whois/DNS-only.
- Purchase requires typed confirmation: either `--yes` or interactive prompt; `--dry-run` prints exactly what would be purchased and the price.

## 6. CLI (`cmd/`, `internal/cli/`)

- `domainbitch query easleyowl.ca`
  - DNS (NS/MX/A), whois summary, availability verdict, purchasability + price, "reserved/advanced purchase" warning.
  - Pretty output: a clean table/spinner (charmbracelet/lipgloss — one dependency family, worth it for "beautiful"). `--json` prints a single structured object (same shape the SDK returns). `--verbose` adds raw whois text and full DNS records.
- `domainbitch purchase easleyowl.ca [--dry-run] [--yes]`
  - No registrar configured → helpful error. Dry-run → full plan, zero side effects. Real run → confirm → purchase → success output with order details.
- `domainbitch version` (stamped by GoReleaser).

## 7. GoReleaser

- `.goreleaser.yaml`: builds linux/macOS/windows × amd64/arm64, archives + checksums, Homebrew tap (optional, config ready but can stay disabled), ldflags version stamping.
- Tag-triggered release; `snapshot` mode for local testing.

## 8. Order of work

1. Repo skeleton, go.mod, cobra root with `--json`/`--verbose`, pretty-printing layer.
2. DNS package + query command (working `domainbitch query x.com` for DNS only).
3. Whois client + parser, referral handling; `.ca` is an explicit test case.
4. Domain/PSL extraction + availability inference.
5. Registrar interface + registry + Cloudflare `Check` wired into `query`.
6. Cloudflare `Purchase` + `purchase` command + dry-run safety.
7. GoReleaser config, README with examples, local release flow (`make release` via gh + goreleaser — no CI server anywhere).
8. Tests: whois parser fixtures, availability inference table tests, registrar mock proving dry-run makes zero mutating calls, DNS mock resolver.

## Dependencies (kept minimal)

- `spf13/cobra` — CLI framework.
- `charmbracelet/lipgloss` (+ maybe `table`) — output beauty.
- PSL data — vendored snapshot or `weppos/publicsuffix-go`.
- Stdlib for DNS + whois. Nothing else.

## Risks / decisions to flag

- Whois is inconsistent per-TLD; the parser will be a maintained-forever surface. Plan starts with IANA referral + key extraction, not full parsing.
- Cloudflare Registrar only supports transfer-in for many TLDs; actual purchasability of new registrations is TLD-dependent. `Check` must reflect what the API says, not assumptions.
- Rate limits on whois servers (especially CIRA for `.ca`): sequential lookups, small backoff, cache per run.

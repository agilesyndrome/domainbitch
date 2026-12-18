# domainbitch

Research and purchase domains from the terminal — or from your own Go code.

`domainbitch` answers *is this domain free?* (DNS + whois, flagging reserved
and premium domains) and *buy it* (registrar plugins, Cloudflare first), with
beautiful output and a machine-readable `--json` mode on every command.

## Install

From source (Go 1.27+):

```
go install github.com/agilesyndrome/domainbitch@latest
```

Releases for linux / macOS / windows (amd64 + arm64) are built locally by
GoReleaser — see `make release` below.

## Research a domain

![query demo](docs/media/query.png)

```
domainbitch query example.com
domainbitch query example.com --verbose   # adds raw whois text + all DNS detail
domainbitch query example.com --json      # machine-readable contract
```

`query` shows DNS (NS, MX, A), the whois summary, and a verdict:

- `available` — no DNS records and the registry says the domain is free
- `registered` — records and/or a whois record exist
- `reserved` — held for advanced purchase only
- `premium` — available at a premium price
- `unknown` — evidence conflicts or is inconclusive (never guessed)

With a registrar configured, `query` also shows the real purchasability and
price.

## Purchase a domain (safely)

![purchase dry-run demo](docs/media/purchase.png)

```
domainbitch purchase example.com --dry-run   # validate + price only. no changes.
domainbitch purchase example.com             # interactive [y/N] confirmation
domainbitch purchase example.com --yes       # script it, skip the prompt
```

`--dry-run` makes **zero mutating calls** to the registrar API — it is
contractually enforced in the SDK and proven by unit tests that fail on any
non-GET request. Real purchases always require `--yes` or an explicit
interactive confirmation.

## Brainstorm domains from an idea (LLM)

![brainstorm demo](docs/media/brainstorm.png)

```
echo "A document management system based in Canada" | domainbitch
domainbitch brainstorm "A document management system based in Canada"   # same, explicit
```

The LLM suggests candidate domains; invalid or duplicate ones are dropped,
and each survivor gets the full DNS + whois + registrar research. The result
is a table of domains with verdicts and prices, then:

- pick a **number** to buy — this runs the normal `purchase` flow (dry-run
  pricing, then an explicit `[y/N]`; the LLM never buys anything, ever)
- press **r** to re-roll (fresh suggestions)
- anything else quits

```
export OPENROUTER_API_KEY=...            # OpenRouter (default model: openai/gpt-4o-mini)
export LLM_MODEL=openai/gpt-4o-mini      # any other model

# or point at any OpenAI-compatible endpoint:
export LLM_API_KEY=... LLM_BASE_URL=http://localhost:11434/v1 LLM_MODEL=llama3
```

`--json` prints `{idea, model, results}` without prompts.

Customize the suggestion prompt:

```
domainbitch brainstorm --show-system-prompt > custom-prompt.txt
# edit custom-prompt.txt, then:
domainbitch brainstorm --system-prompt custom-prompt.txt "my idea"
```

### Registrar configuration

Credentials come from the environment:

```
export CLOUDFLARE_API_TOKEN=...      # registrar API token
export CLOUDFLARE_ACCOUNT_ID=...     # Cloudflare account id
```

Without them, `query` still works (whois + DNS only) and purchase explains
exactly which variables are missing.

## Use it as a Go SDK

The CLI is a thin shell over the SDK in `pkg/`:

```go
import (
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	_ "github.com/agilesyndrome/domainbitch/pkg/registrar/cloudflare"
)

res := domain.Query(ctx, net.DefaultResolver, &net.Dialer{}, nil, "example.com", false)
fmt.Println(res.Verdict, res.Reasons)
```

Adding a registrar is one package implementing `registrar.Registrar`
(`Name`, `Check`, `Purchase`) — see `pkg/registrar/registrar.go`. The
`DryRun` contract is documented on the interface: no mutating calls in
dry-run mode, ever.

## Demos

The screenshots above are real captures, taken with [vhs](https://github.com/charmbracelet/vhs)
from the tape files in `docs/media/` (`vhs docs/media/query.tape`, etc.).
Registrar and LLM credentials were sourced from 1Password via
[`openv`](https://github.com/agilesyndrome/openv) — the terminal
captures contain only research output, never credentials. The purchase
demo uses a purchasable domain, since example.com cannot be bought.

## Development

Everything is local — no CI server anywhere. `make` is the pipeline and
GoReleaser does the release, using your `gh` login for the upload.

- `make test` — the whole offline suite (mock resolvers, dialers, transports).
- `make check` — vet + test + lint.
- `make snapshot` — local release build, nothing published.
- `make verify` — validate the GoReleaser config.
- `make release VERSION=v1.0.0` — bump, annotated tag, push, then
  `goreleaser release --clean` (GitHub token comes from `gh auth token`).
  `VERSION=patch|minor|major` auto-bumps the last tag.

There are deliberately **no GitHub Actions workflows**; see
`docs/development/domainbitch-v1.md` for the architecture and story plan.


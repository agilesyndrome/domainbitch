package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/agilesyndrome/domainbitch/internal/cli"
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/llm"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

// suggester is the LLM seam: suggest domains, never purchase.
type suggester interface {
	Suggest(ctx context.Context, system, idea string, n int) ([]string, error)
	Model() string
}

// Test seam for the LLM; production reads env config via pkg/llm.
var newLLM = func() (suggester, error) { return llm.NewFromEnv() }

// brainstormJSON is the --json contract of the brainstorm flow.
type brainstormJSON struct {
	Idea    string               `json:"idea"`
	Model   string               `json:"model"`
	Results []domain.QueryResult `json:"results"`
}

func newBrainstormCmd(o *options) *cobra.Command {
	var count int
	var registrarName, systemPromptPath string
	var showSystemPrompt bool
	c := &cobra.Command{
		Use:   "brainstorm [idea]",
		Short: "Turn a project idea into domain candidates: LLM suggests, domainbitch researches",
		Long: "brainstorm asks an LLM (OpenRouter by default) for domain-name candidates for a\n" +
			"project idea, drops the invalid ones, and researches the rest with the usual\n" +
			"DNS + whois + registrar pipeline. Nothing is ever purchased automatically:\n" +
			"you pick a domain and confirm, exactly like `purchase`.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// --show-system-prompt: dump the prompt for customization, exit.
			if showSystemPrompt {
				_, err := fmt.Fprintln(c.OutOrStdout(), llm.DefaultSystemPrompt)
				return err
			}
			system, err := readSystemPrompt(systemPromptPath)
			if err != nil {
				return err
			}
			idea, err := readIdea(c, args)
			if err != nil {
				return err
			}
			if idea == "" {
				return errors.New("no idea given: pass it as an argument or pipe it on stdin")
			}
			return runBrainstorm(c, *o, registrarName, count, system, idea)
		},
	}
	c.Flags().IntVar(&count, "count", 8, "number of domain suggestions to request")
	c.Flags().StringVar(&registrarName, "registrar", "", "registrar plugin for purchase checks (default: the only registered one)")
	c.Flags().BoolVar(&showSystemPrompt, "show-system-prompt", false, "print the system prompt used for suggestions and exit")
	c.Flags().StringVar(&systemPromptPath, "system-prompt", "", "file with a custom system prompt (start from --show-system-prompt output)")
	return c
}

// readSystemPrompt loads a custom prompt file; empty path means the default.
func readSystemPrompt(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read system prompt: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// runBrainstorm is the whole flow: suggest → validate → research → table →
// pick / re-roll / quit. The only purchase path is runPurchaseFlow, which
// still demands an explicit y/N — the LLM never buys.
func runBrainstorm(c *cobra.Command, o options, registrarName string, count int, system, idea string) error {
	ctx := c.Context()
	out := c.OutOrStdout()
	reg := pickRegistrar(c, registrarName)

	// The idea may arrive on a piped stdin (exhausted after readIdea), so
	// interactive prompts read the controlling terminal instead.
	tty, err := openTTY()
	if err == nil {
		defer func() { _ = tty.Close() }()
		c.SetIn(tty)
	}

	for {
		client, err := newLLM()
		if err != nil {
			return err
		}
		raw, err := client.Suggest(ctx, system, idea, count)
		if err != nil {
			return err
		}
		results, hidden := queryCandidates(ctx, raw, reg)
		if len(results) == 0 {
			return errors.New("no available domains in this round — run again to re-roll")
		}
		if o.JSON {
			return cli.Render(out, brainstormJSON{Idea: idea, Model: client.Model(), Results: results}, cli.Options{JSON: true})
		}
		if err := cli.RenderBrainstorm(out, idea, client.Model(), results, hidden); err != nil {
			return err
		}
		if c.InOrStdin() == os.Stdin { // no terminal: scripted output only
			fmt.Fprintln(out, "to buy: domainbitch purchase <domain>")
			return nil
		}
		fmt.Fprint(out, "\npick a number to buy · r re-roll · anything else quits\n> ")
		line, err := bufio.NewReader(c.InOrStdin()).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		choice := strings.TrimSpace(line)
		if !strings.EqualFold(choice, "r") {
			n, convErr := strconv.Atoi(choice)
			if convErr != nil || n < 1 || n > len(results) {
				return nil
			}
			return buyCandidate(c, reg, results[n-1].Domain, o)
		}
		// re-roll: fresh suggestions from the LLM
	}
}

// buyCandidate hands a picked domain to the standard purchase flow:
// dry-run pricing, explicit y/N, then purchase. No automatic path exists.
func buyCandidate(c *cobra.Command, reg registrar.Registrar, host string, o options) error {
	if reg == nil {
		_, err := fmt.Fprintf(c.OutOrStdout(), "no registrar configured — run: domainbitch purchase %s\n", host)
		return err
	}
	return runPurchaseFlow(c, reg, host, o, false, false)
}

// queryCandidates drops invalid/duplicate suggestions (LLM output is
// untrusted input) and researches the survivors concurrently. Each result
// slot is written by exactly one goroutine. It returns the buyable results
// plus how many suggestions were hidden (invalid, duplicate, registered or
// unverifiable).
func queryCandidates(ctx context.Context, raw []string, reg registrar.Registrar) ([]domain.QueryResult, int) {
	seen := map[string]bool{}
	var hosts []string
	for _, s := range raw {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		if _, err := domain.DomainParts(s); err != nil {
			continue
		}
		seen[s] = true
		hosts = append(hosts, s)
	}
	resolver, dialer := newDNSResolver(), newWhoisDialer()
	res := make([]domain.QueryResult, len(hosts))
	var wg sync.WaitGroup
	for i, h := range hosts {
		wg.Add(1)
		go func(i int, h string) {
			defer wg.Done()
			res[i] = domain.Query(ctx, resolver, dialer, reg, h, false)
		}(i, h)
	}
	wg.Wait()
	// Only buyable domains are worth table space: registered is noise, and
	// unknown here usually means DNS says taken.
	keep := res[:0]
	for _, r := range res {
		switch r.Verdict {
		case domain.VerdictAvailable, domain.VerdictPremium, domain.VerdictReserved:
			keep = append(keep, r)
		}
	}
	return keep, len(raw) - len(keep)
}

// readIdea takes the idea from args or all of stdin (trimmed).
func readIdea(c *cobra.Command, args []string) (string, error) {
	if len(args) > 0 {
		return strings.TrimSpace(args[0]), nil
	}
	data, err := io.ReadAll(c.InOrStdin())
	if err != nil {
		return "", fmt.Errorf("read idea from stdin: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// openTTY returns the controlling terminal for prompts when stdin is a
// pipe; error means non-interactive (table only, no prompts). Test seam.
var openTTY = func() (*os.File, error) {
	return os.Open("/dev/tty")
}

// stdinIsPiped reports whether the root command was fed input, e.g.
// echo "idea" | domainbitch.
func stdinIsPiped() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice == 0
}

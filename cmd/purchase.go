package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agilesyndrome/domainbitch/internal/cli"
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
)

func newPurchaseCmd(o *options) *cobra.Command {
	var dryRun, yes bool
	var registrarName string
	c := &cobra.Command{
		Use:   "purchase <domain>",
		Short: "Purchase a domain (--dry-run previews safely without buying)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			host := args[0]
			if _, err := domain.DomainParts(host); err != nil {
				return fmt.Errorf("invalid domain %q: %w", host, err)
			}
			reg, err := resolveRegistrar(c, registrarName)
			if err != nil {
				return err
			}
			return runPurchaseFlow(c, reg, host, *o, dryRun, yes)
		},
	}
	c.Flags().BoolVar(&dryRun, "dry-run", false, "validate and price the purchase without buying (no changes made)")
	c.Flags().BoolVar(&yes, "yes", false, "skip the interactive confirmation prompt")
	c.Flags().StringVar(&registrarName, "registrar", "", "registrar plugin to use (default: the only registered one)")
	return c
}

// runPurchaseFlow is the safe purchase path shared by purchase and
// brainstorm: dry-run first (validation and pricing reads only), then an
// explicit y/N confirmation unless --yes/--dry-run, then the real purchase.
func runPurchaseFlow(c *cobra.Command, reg registrar.Registrar, host string, o options, dryRun, yes bool) error {
	ctx := c.Context()
	out := c.OutOrStdout()

	// Every path starts with the safe dry-run call: validation and
	// pricing reads only, no cart, no order.
	plan, err := reg.Purchase(ctx, host, registrar.PurchaseOptions{DryRun: true})
	if err != nil {
		return err
	}
	renderOpts := cli.Options{JSON: o.JSON, Verbose: o.Verbose}
	if dryRun {
		return cli.Render(out, plan, renderOpts)
	}
	if !yes {
		ok, err := confirm(c, fmt.Sprintf("Purchase %s for %s", host, priceLabel(plan)))
		if err != nil {
			return err
		}
		if !ok {
			_, err := fmt.Fprintln(out, "aborted — nothing was purchased")
			return err
		}
	}
	res, err := reg.Purchase(ctx, host, registrar.PurchaseOptions{DryRun: false})
	if err != nil {
		return err
	}
	return cli.Render(out, res, renderOpts)
}

// resolveRegistrar picks --registrar, or the sole registered plugin.
func resolveRegistrar(c *cobra.Command, name string) (registrar.Registrar, error) {
	if name != "" {
		return registrar.Get(name)
	}
	names := registrar.List()
	if len(names) == 1 {
		return registrar.Get(names[0])
	}
	return nil, fmt.Errorf("no registrar selected; use --registrar (registered: %v)", names)
}

// confirm asks the user y/N on stdin.
func confirm(c *cobra.Command, what string) (bool, error) {
	if _, err := fmt.Fprintf(c.OutOrStdout(), "%s? [y/N] ", what); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(c.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.TrimSpace(line)
	return answer == "y" || strings.EqualFold(answer, "yes"), nil
}

func priceLabel(p registrar.PurchaseResult) string {
	if p.Price == nil {
		return "an unknown price"
	}
	return fmt.Sprintf("%.2f %s", p.Price.Amount, p.Price.Currency)
}

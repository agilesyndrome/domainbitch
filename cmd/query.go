package cmd

import (
	"fmt"
	"net"

	"github.com/spf13/cobra"

	"github.com/agilesyndrome/domainbitch/internal/cli"
	"github.com/agilesyndrome/domainbitch/pkg/dns"
	"github.com/agilesyndrome/domainbitch/pkg/domain"
	"github.com/agilesyndrome/domainbitch/pkg/registrar"
	"github.com/agilesyndrome/domainbitch/pkg/whois"
)

// Test seams: production defaults, overridable in unit tests so no test
// ever touches the network.
var (
	newDNSResolver = func() dns.Resolver { return net.DefaultResolver }
	newWhoisDialer = func() whois.Dialer { return &net.Dialer{} }
)

func newQueryCmd(o *options) *cobra.Command {
	var registrarName string
	c := &cobra.Command{
		Use:   "query <domain>",
		Short: "Research a domain: DNS records, whois and purchasability",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			host := args[0]
			// Validate before any lookup: raw input never reaches a lookup
			// or an API path unchecked.
			if _, err := domain.DomainParts(host); err != nil {
				return fmt.Errorf("invalid domain %q: %w", host, err)
			}
			res := domain.Query(c.Context(), newDNSResolver(), newWhoisDialer(), pickRegistrar(c, registrarName), host, o.Verbose)
			return cli.Render(c.OutOrStdout(), res, cli.Options{JSON: o.JSON, Verbose: o.Verbose})
		},
	}
	c.Flags().StringVar(&registrarName, "registrar", "", "registrar plugin for purchase checks (default: the only registered one)")
	return c
}

// pickRegistrar returns the requested plugin, the sole registered one, or
// nil (query degrades gracefully — research works without a registrar).
func pickRegistrar(c *cobra.Command, name string) registrar.Registrar {
	if name != "" {
		r, err := registrar.Get(name)
		if err != nil {
			fmt.Fprintln(c.ErrOrStderr(), err)
			return nil
		}
		return r
	}
	if names := registrar.List(); len(names) == 1 {
		r, _ := registrar.Get(names[0])
		return r
	}
	return nil
}

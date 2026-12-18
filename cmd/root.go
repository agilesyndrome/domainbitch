// Package cmd wires the domainbitch CLI: commands only parse flags, call
// the SDK and render output. No business logic lives here.
package cmd

import (
	"github.com/spf13/cobra"

	_ "github.com/agilesyndrome/domainbitch/pkg/registrar/cloudflare" // register the cloudflare plugin
)

// Version is stamped at build time by GoReleaser (-X .../cmd.Version).
var Version = "dev"

// options carries the global flags shared by every command.
type options struct {
	JSON    bool
	Verbose bool
}

func newRootCmd(o *options) *cobra.Command {
	root := &cobra.Command{
		Use:   "domainbitch",
		Short: "Research and purchase domains: whois, DNS and registrar lookups",
		RunE: func(c *cobra.Command, args []string) error {
			// echo "my project idea" | domainbitch → brainstorm flow
			if len(args) == 0 && stdinIsPiped() {
				idea, err := readIdea(c, nil)
				if err != nil {
					return err
				}
				if idea == "" {
					return c.Help()
				}
				return runBrainstorm(c, *o, "", 8, "", idea)
			}
			return c.Help()
		},
	}
	root.PersistentFlags().BoolVar(&o.JSON, "json", false, "emit machine-readable JSON instead of pretty output")
	root.PersistentFlags().BoolVar(&o.Verbose, "verbose", false, "include raw data (full whois text, all DNS records)")
	root.AddCommand(newQueryCmd(o), newPurchaseCmd(o), newBrainstormCmd(o), newVersionCmd(o))
	return root
}

// Execute runs the CLI and returns the process exit error.
func Execute() error {
	_, err := newRootCmd(&options{}).ExecuteC()
	return err
}

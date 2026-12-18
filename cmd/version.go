package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCmd(o *options) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the domainbitch version",
		RunE: func(c *cobra.Command, args []string) error {
			if o.JSON {
				return writeJSON(c.OutOrStdout(), map[string]string{"version": Version})
			}
			_, err := fmt.Fprintf(c.OutOrStdout(), "domainbitch version %s\n", Version)
			return err
		},
	}
}

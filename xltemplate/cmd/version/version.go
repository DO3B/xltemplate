// Package version implements the xltemplate version subcommand.
package version

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Version is the xltemplate version string. It can be overridden at build time with -ldflags.
var Version = "v2.1.4"

// NewCmdVersion creates a new version command that writes the current version to w.
func NewCmdVersion(w io.Writer) *cobra.Command {
	versionCmd := cobra.Command{
		Use:     "version",
		Short:   "Prints the xltemplate version",
		Example: `xltemplate version`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return Run(w)
		},
	}

	return &versionCmd
}

// Run prints the current xltemplate version to w.
func Run(w io.Writer) error {
	_, err := fmt.Fprintln(w, Version)
	return err
}

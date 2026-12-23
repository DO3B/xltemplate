// Package cmd implements the root xltemplate CLI command and wires subcommands.
package cmd

import (
	"do3b/xltemplate/cmd/build"
	"do3b/xltemplate/cmd/version"
	"io"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
	"sigs.k8s.io/kustomize/kyaml/filesys"
)

// Verbose enables DEBUG-level structured logging when set to true.
var Verbose bool

// NewRootCmd builds the root xltemplate command with its subcommands and persistent flags.
func NewRootCmd(fileSystem filesys.FileSystem, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "xltemplate",
		Short: "A quick utility to build template",
		Long: `xltemplate is a utility that builds template files
from a source file, patterns, and a set of variables.`,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			if Verbose {
				slog.SetLogLoggerLevel(slog.LevelDebug)
			}
		},
	}

	cmd.SetOut(out)
	cmd.PersistentFlags().BoolVarP(&Verbose, "verbose", "v", false, "Enable verbose output")
	cmd.AddCommand(
		build.NewCmdBuild(fileSystem, out),
		version.NewCmdVersion(out),
	)

	return cmd
}

// Execute builds and runs the root command, exiting with status 1 on error.
func Execute() {
	cmd := NewRootCmd(filesys.MakeFsOnDisk(), os.Stdout)
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}

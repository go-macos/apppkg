// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

// Command apppkg builds a macOS installer package (.pkg) from an application
// bundle, on any host, reproducibly and without install scripts.
package main

import (
	"fmt"
	"os"

	"github.com/go-hamadryad/hamadryad/cobra"

	"github.com/go-macos/apppkg"
)

// osExit is replaced by tests.
var osExit = os.Exit

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "apppkg:", err)
		osExit(1)
	}
}

// RootCmd returns the apppkg command.
func RootCmd() *cobra.Command {
	var s apppkg.Spec
	cmd := &cobra.Command{
		Use:           "apppkg [flags] APP.app",
		Short:         "Build a macOS installer package (.pkg) from an app bundle",
		Long:          "Build a macOS installer package from an application bundle, in pure Go.\nThe output is unsigned, reproducible and carries no install scripts.",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s.App = args[0]
			if s.Output == "" {
				return fmt.Errorf("--output is required")
			}
			if err := apppkg.Build(s); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), s.Output)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&s.Output, "output", "o", "", "package file to write (required)")
	f.StringVar(&s.Title, "title", "", "installer window title (default: bundle name)")
	f.StringVar(&s.Identifier, "identifier", "", "package identifier (default: CFBundleIdentifier)")
	f.StringVar(&s.Version, "version", "", "package version (default: CFBundleShortVersionString)")
	f.StringVar(&s.InstallLocation, "install-location", "", "install directory (default /Applications)")
	f.StringVar(&s.Welcome, "welcome", "", "Introduction text (.html, .rtf, .txt)")
	f.StringVar(&s.ReadMe, "readme", "", "Read Me text (.html, .rtf, .txt)")
	f.StringVar(&s.License, "license", "", "License text (.html, .rtf, .txt); the License step appears only with it")
	f.StringVar(&s.Conclusion, "conclusion", "", "Summary text (.html, .rtf, .txt)")
	f.StringVar(&s.Background, "background", "", "watermark image (.png, .jpg, .tiff, .pdf)")
	f.StringVar(&s.BackgroundAlignment, "background-alignment", "", "watermark alignment (default bottomleft)")
	f.StringVar(&s.HostArchitectures, "host-architectures", "", "e.g. arm64,x86_64")
	f.StringVar(&s.MinOSVersion, "min-os-version", "", "e.g. 13.0")
	return cmd
}

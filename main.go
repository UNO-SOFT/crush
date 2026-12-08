// Package main is the entry point for the Crush CLI.
package main

import (
	"log/slog"
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/charmbracelet/crush/internal/cmd"
	_ "github.com/charmbracelet/crush/internal/dns"
	"github.com/charmbracelet/crush/internal/sandbox"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	// A sandboxed bash command re-executes this binary to apply its
	// Landlock policy before becoming the command itself. That has to
	// happen before any config, database, or terminal setup, so the child
	// costs nothing beyond the syscalls it needs.
	if len(os.Args) > 1 && os.Args[1] == sandbox.ChildCommand {
		os.Exit(sandbox.RunChild())
	}

	if os.Getenv("CRUSH_PROFILE") != "" {
		go func() {
			slog.Info("Serving pprof at localhost:6060")
			if httpErr := http.ListenAndServe("localhost:6060", nil); httpErr != nil {
				slog.Error("Failed to pprof listen", "error", httpErr)
			}
		}()
	}

	cmd.Execute()
}

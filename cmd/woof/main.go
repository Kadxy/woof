package main

import (
	"fmt"
	"io"
	"os"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const rootHelp = `woof — Minimal Bark push notifier CLI for AI agents.

Usage:
  woof <command> [flags]

Commands:
  send      Send a notification
  version   Print version
  help      Show help
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"help"}
	}
	switch args[0] {
	case "send":
		if err := runSend(args[1:], stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "woof: %v\n", err)
			return 1
		}
		return 0
	case "__internal":
		if len(args) > 1 && args[1] == "session-start" {
			runSessionStart(os.Stdin, stdout)
		}
		return 0
	case "version", "-v", "--version":
		_, _ = fmt.Fprintf(stdout, "woof %s (commit: %s, built: %s)\n", version, commit, date)
		return 0
	case "help", "-h", "--help":
		if len(args) > 1 && args[1] == "send" {
			_ = runSend([]string{"--help"}, stdout)
			return 0
		}
		_, _ = fmt.Fprint(stdout, rootHelp)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "woof: unknown command %q\n\n%s", args[0], rootHelp)
		return 2
	}
}

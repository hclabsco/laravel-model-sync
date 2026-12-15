// Package cli runs the modelsync command line.
package cli

import (
	"context"
	"fmt"
	"io"
)

const usage = `modelsync keeps Laravel Go models in step with the database their migrations build.

Usage:
  modelsync check [--dir DIR] [--models PKG] [--json]
  modelsync sync  [--dir DIR] [--models PKG] --table TABLE

The database is DATABASE_URL, from the environment or DIR/.env.
`

// Run runs the command line with args (without the program name), reading
// environment variables through env, and returns the exit code: 0 when the
// models match the database, 1 when there is an error-level drift, 2 when the
// command could not run.
func Run(ctx context.Context, args []string, env func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	switch args[0] {
	case "check":
		return check(ctx, args[1:], env, stdout, stderr)
	case "sync":
		return syncTable(ctx, args[1:], env, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "modelsync: unknown command %q\n\n%s", args[0], usage)

	return 2
}

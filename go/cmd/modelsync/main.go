// Command modelsync checks Laravel Go models against the database their
// migrations build, and writes models for new tables.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/hclabsco/laravel-model-sync/go/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

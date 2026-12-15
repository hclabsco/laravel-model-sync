// Package modelsync adds modelsync:check and modelsync:sync to a Laravel Go
// application, so `laravel list` shows them next to the framework's commands.
package modelsync

import (
	"context"
	"flag"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/hclabsco/laravel-model-sync/go/internal/cli"
)

// Package is the modelsync package. Install it with laravel.Options.Packages.
type Package struct{}

// New returns the package.
func New() *Package {
	return &Package{}
}

// Register installs the package's commands.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	app.Commands(&checkCommand{env: env}, &syncCommand{env: env})

	return nil
}

// checkCommand reports models that drift from the migrated database.
type checkCommand struct {
	env    *config.Env
	models string
	json   bool
}

func (*checkCommand) Name() string { return "modelsync:check" }
func (*checkCommand) Description() string {
	return "Fail when a model struct drifts from its database table"
}

func (c *checkCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.models, "models", "./models", "package pattern of the models")
	flags.BoolVar(&c.json, "json", false, "print the drifts as JSON")
}

func (c *checkCommand) Run(ctx context.Context, con *console.Console) error {
	args := []string{"check", "--dir", ".", "--models", c.models}
	if c.json {
		args = append(args, "--json")
	}

	return run(ctx, con, c.env, args)
}

// syncCommand writes a model for a table, or adds the fields it lacks.
type syncCommand struct {
	env    *config.Env
	models string
	table  string
}

func (*syncCommand) Name() string { return "modelsync:sync" }
func (*syncCommand) Description() string {
	return "Write a model for a table, or add the fields it lacks"
}

func (c *syncCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.models, "models", "./models", "package pattern of the models")
	flags.StringVar(&c.table, "table", "", "table to write or update the model for")
}

func (c *syncCommand) Run(ctx context.Context, con *console.Console) error {
	return run(ctx, con, c.env, []string{"sync", "--dir", ".", "--models", c.models, "--table", c.table})
}

// run runs the command line tool with the application's environment, so the
// command uses the same DATABASE_URL as the application.
func run(ctx context.Context, con *console.Console, env *config.Env, args []string) error {
	lookup := func(name string) string {
		value, _ := env.Lookup(name)

		return value
	}
	if code := cli.Run(ctx, args, lookup, con.Stdout(), con.Stderr()); code != 0 {
		return console.Exit(code)
	}

	return nil
}

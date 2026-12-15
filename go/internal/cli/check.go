package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/hclabsco/laravel-model-sync/go/compare"
	"github.com/hclabsco/laravel-model-sync/go/internal/pgschema"
	"github.com/hclabsco/laravel-model-sync/go/load"
)

type options struct {
	dir    string
	models string
	json   bool
	table  string
}

func parse(name string, args []string, stderr io.Writer) (options, bool) {
	var o options
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.dir, "dir", ".", "the application's directory, where go.mod is")
	fs.StringVar(&o.models, "models", "./models", "the package that holds the models")
	if name == "check" {
		fs.BoolVar(&o.json, "json", false, "print the drifts as JSON")
	}
	if name == "sync" {
		fs.StringVar(&o.table, "table", "", "the table to write a model for")
	}
	if err := fs.Parse(args); err != nil {
		return o, false
	}

	return o, true
}

// inspect loads the models and the database's tables.
func inspect(ctx context.Context, o options, env func(string) string, stderr io.Writer) ([]compare.Model, map[string][]compare.Column, bool) {
	url, err := databaseURL(o.dir, env)
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return nil, nil, false
	}
	models, err := load.Models(o.dir, o.models)
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return nil, nil, false
	}
	tables, err := pgschema.Tables(ctx, url)
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return nil, nil, false
	}

	return models, tables, true
}

func check(ctx context.Context, args []string, env func(string) string, stdout, stderr io.Writer) int {
	o, ok := parse("check", args, stderr)
	if !ok {
		return 2
	}
	models, tables, ok := inspect(ctx, o, env, stderr)
	if !ok {
		return 2
	}

	drifts := compare.Compare(models, tables)
	relativize(drifts, o.dir)

	if o.json {
		if drifts == nil {
			drifts = []compare.Drift{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(drifts)
	} else {
		printDrifts(stdout, drifts, len(models))
	}

	for _, d := range drifts {
		if d.Level == compare.LevelError {
			return 1
		}
	}

	return 0
}

func printDrifts(w io.Writer, drifts []compare.Drift, models int) {
	errors := 0
	for _, d := range drifts {
		fmt.Fprintf(w, "%s:%d: %s: %s\n", d.File, d.Line, d.Level, d.Message)
		if d.Level == compare.LevelError {
			errors++
		}
	}
	if len(drifts) == 0 {
		fmt.Fprintf(w, "%s checked, no drift\n", count(models, "model"))
		return
	}
	fmt.Fprintf(w, "%s checked: %s, %s\n", count(models, "model"), count(errors, "error"), count(len(drifts)-errors, "warning"))
}

// relativize shows positions relative to the application's directory, the
// way the Go toolchain prints them.
func relativize(drifts []compare.Drift, dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	for i, d := range drifts {
		if rel, err := filepath.Rel(abs, d.File); err == nil {
			drifts[i].File = filepath.ToSlash(rel)
		}
	}
}

// count writes n with word, in the plural unless n is 1.
func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}

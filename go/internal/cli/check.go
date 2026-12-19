package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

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

// parse reads the flags. A code of -1 means run the command; any other code
// is the exit code, 0 for --help.
func parse(name string, args []string, stderr io.Writer) (options, int) {
	var o options
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.dir, "dir", ".", "a directory inside the application; modelsync uses the nearest go.mod at or above it")
	fs.StringVar(&o.models, "models", "./models", "the package that holds the models")
	if name == "check" {
		fs.BoolVar(&o.json, "json", false, "print the drifts as JSON")
	}
	if name == "sync" {
		fs.StringVar(&o.table, "table", "", "the table to write a model for")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, 0
		}
		return o, 2
	}
	root, err := appRoot(o.dir)
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return o, 2
	}
	o.dir = root

	return o, -1
}

// appRoot finds the application the way the go command finds its module: the
// nearest directory at or above dir that holds a go.mod.
func appRoot(dir string) (string, error) {
	start, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := start; ; {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("no go.mod in %s or any directory above it: run modelsync inside the application, or pass --dir", start)
		}
		d = parent
	}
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
	o, code := parse("check", args, stderr)
	if code >= 0 {
		return code
	}
	models, tables, ok := inspect(ctx, o, env, stderr)
	if !ok {
		return 2
	}

	models = slices.DeleteFunc(models, func(m compare.Model) bool {
		_, exists := tables[m.Table]
		return m.PreviewCandidate && !exists
	})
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

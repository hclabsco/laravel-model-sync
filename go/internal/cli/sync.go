package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/hclabsco/laravel-model-sync/go/compare"
	"github.com/hclabsco/laravel-model-sync/go/internal/gen"
	"github.com/hclabsco/laravel-model-sync/go/load"
)

func syncTable(ctx context.Context, args []string, env func(string) string, stdout, stderr io.Writer) int {
	o, code := parse("sync", args, stderr)
	if code >= 0 {
		return code
	}
	if o.table == "" {
		fmt.Fprintln(stderr, "modelsync: sync needs --table")
		return 2
	}
	models, tables, ok := inspect(ctx, o, env, stderr)
	if !ok {
		return 2
	}
	columns, ok := tables[o.table]
	if !ok {
		fmt.Fprintf(stderr, "modelsync: table %q does not exist in the database: run your migrations first\n", o.table)
		return 2
	}

	// The report waits until the result is known to compile.
	var report bytes.Buffer
	var restore func()
	var err error
	if m, found := modelFor(models, o.table); found {
		restore, err = addMissing(&report, o.dir, m, columns)
	} else {
		restore, err = writeNew(&report, o, columns)
	}
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return 2
	}
	// The models must still compile, or every later check fails to run.
	if _, err := load.Models(o.dir, o.models); err != nil {
		restore()
		fmt.Fprintf(stderr, "modelsync: the models package does not compile after the sync, so nothing was changed: %v\n", err)
		return 2
	}
	_, _ = report.WriteTo(stdout)

	return 0
}

func modelFor(models []compare.Model, table string) (compare.Model, bool) {
	for _, m := range models {
		if m.Table == table {
			return m, true
		}
	}

	return compare.Model{}, false
}

// addMissing adds fields for the columns m has none for. The returned
// function puts the file back as it was.
func addMissing(stdout io.Writer, dir string, m compare.Model, columns []compare.Column) (func(), error) {
	mapped := map[string]bool{}
	for _, f := range m.Fields {
		mapped[f.Column] = true
	}
	var missing []compare.Column
	for _, c := range columns {
		if !mapped[c.Name] {
			missing = append(missing, c)
		}
	}

	original, err := os.ReadFile(m.File)
	if err != nil {
		return nil, err
	}
	restore := func() { _ = os.WriteFile(m.File, original, 0o644) }
	added, skipped, taken, err := gen.AddFields(m.File, m.Name, missing)
	if err != nil {
		return nil, err
	}
	rel := relPath(dir, m.File)
	reportSkipped(stdout, rel, skipped)
	for _, t := range taken {
		fmt.Fprintf(stdout, "%s: column %s.%s needs field %s.%s, which already exists: add it by hand\n", rel, m.Table, t.Column.Name, m.Name, t.Field)
	}
	if len(added) == 0 {
		if len(taken) == 0 {
			fmt.Fprintf(stdout, "%s already matches table %s\n", m.Name, m.Table)
		}
		return restore, nil
	}
	fmt.Fprintf(stdout, "added %s to %s in %s: %s\n", count(len(added), "field"), m.Name, rel, strings.Join(added, ", "))

	return restore, nil
}

// writeNew writes a model file for the table. The returned function removes
// the file again.
func writeNew(stdout io.Writer, o options, columns []compare.Column) (func(), error) {
	if !slices.ContainsFunc(columns, func(c compare.Column) bool { return c.Name == "id" }) {
		return nil, fmt.Errorf("table %s has no id column: a Laravel Go model needs an ID field, so write this struct by hand", o.table)
	}
	pkgDir := filepath.Join(o.dir, filepath.FromSlash(strings.TrimPrefix(o.models, "./")))
	name, src, skipped, err := gen.NewModel(filepath.Base(pkgDir), o.table, columns)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(pkgDir, db.ColumnName(name)+".go")
	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("%s already exists and has no model for table %s: add it by hand", relPath(o.dir, path), o.table)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return nil, err
	}
	restore := func() { _ = os.Remove(path) }
	rel := relPath(o.dir, path)
	reportSkipped(stdout, rel, skipped)
	fmt.Fprintf(stdout, "wrote %s: %s with %s for table %s\n", rel, name, count(len(columns)-len(skipped), "field"), o.table)

	return restore, nil
}

func reportSkipped(w io.Writer, file string, skipped []compare.Column) {
	for _, c := range skipped {
		fmt.Fprintf(w, "%s: column %s is %s, which has no Go type here: add its field by hand\n", file, c.Name, c.DataType)
	}
}

func relPath(dir, path string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return path
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if rel, err := filepath.Rel(abs, absPath); err == nil {
		return filepath.ToSlash(rel)
	}

	return path
}

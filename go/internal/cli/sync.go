package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/db"

	"github.com/hclabsco/laravel-model-sync/go/compare"
	"github.com/hclabsco/laravel-model-sync/go/internal/gen"
)

func syncTable(ctx context.Context, args []string, env func(string) string, stdout, stderr io.Writer) int {
	o, ok := parse("sync", args, stderr)
	if !ok {
		return 2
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

	var err error
	if m, found := modelFor(models, o.table); found {
		err = addMissing(stdout, o.dir, m, columns)
	} else {
		err = writeNew(stdout, o, columns)
	}
	if err != nil {
		fmt.Fprintf(stderr, "modelsync: %v\n", err)
		return 2
	}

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

func addMissing(stdout io.Writer, dir string, m compare.Model, columns []compare.Column) error {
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

	added, skipped, err := gen.AddFields(m.File, m.Name, missing)
	if err != nil {
		return err
	}
	rel := relPath(dir, m.File)
	reportSkipped(stdout, rel, skipped)
	if len(added) == 0 {
		fmt.Fprintf(stdout, "%s already matches table %s\n", m.Name, m.Table)
		return nil
	}
	fmt.Fprintf(stdout, "added %s to %s in %s: %s\n", count(len(added), "field"), m.Name, rel, strings.Join(added, ", "))

	return nil
}

func writeNew(stdout io.Writer, o options, columns []compare.Column) error {
	pkgDir := filepath.Join(o.dir, filepath.FromSlash(strings.TrimPrefix(o.models, "./")))
	name, src, skipped, err := gen.NewModel(filepath.Base(pkgDir), o.table, columns)
	if err != nil {
		return err
	}
	path := filepath.Join(pkgDir, db.ColumnName(name)+".go")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists and has no model for table %s: add it by hand", relPath(o.dir, path), o.table)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return err
	}
	rel := relPath(o.dir, path)
	reportSkipped(stdout, rel, skipped)
	fmt.Fprintf(stdout, "wrote %s: %s with %s for table %s\n", rel, name, count(len(columns)-len(skipped), "field"), o.table)

	return nil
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

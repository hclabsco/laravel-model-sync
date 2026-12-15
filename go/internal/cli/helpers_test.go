package cli_test

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/internal/cli"
	"github.com/hclabsco/laravel-model-sync/go/internal/testapp"
)

// TestMain clears DATABASE_URL, so a value exported in the developer's shell
// does not reach the tests that read it from .env or expect it to be missing.
func TestMain(m *testing.M) {
	os.Unsetenv("DATABASE_URL")
	os.Exit(m.Run())
}

// app is a copy of a new Laravel Go application with its real migrations run
// on a fresh PostgreSQL database.
type app struct {
	dir   string
	dbURL string
	db    *sql.DB
}

func newApp(t *testing.T) app {
	t.Helper()
	a := testapp.New(t, "testdata/skeleton", "skeleton", nil)

	return app{dir: a.Dir, dbURL: a.DBURL, db: a.DB}
}

func (a app) exec(t *testing.T, query string) {
	t.Helper()
	testapp.App{DB: a.db}.Exec(t, query)
}

// run runs the command line the way a shell would, with DATABASE_URL set.
func (a app) run(args ...string) (int, string) {
	var stdout, stderr bytes.Buffer
	env := func(key string) string {
		if key == "DATABASE_URL" {
			return a.dbURL
		}

		return ""
	}
	code := cli.Run(context.Background(), args, env, &stdout, &stderr)

	return code, stdout.String() + stderr.String()
}

func runWithoutDatabase(args ...string) (int, string) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), args, func(string) string { return "" }, &stdout, &stderr)

	return code, stdout.String() + stderr.String()
}

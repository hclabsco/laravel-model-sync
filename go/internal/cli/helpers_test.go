package cli_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/hclabsco/laravel-model-sync/go/internal/cli"
)

// app is a copy of a new Laravel Go application with its real migrations run
// on a fresh PostgreSQL database.
type app struct {
	dir   string
	dbURL string
	db    *sql.DB
}

// newApp needs MODEL_SYNC_TEST_DATABASE_URL, a PostgreSQL URL whose user may
// create databases.
func newApp(t *testing.T) app {
	t.Helper()
	admin := os.Getenv("MODEL_SYNC_TEST_DATABASE_URL")
	if admin == "" {
		// A skipped database test in CI would pass without testing anything.
		if os.Getenv("CI") != "" {
			t.Fatal("MODEL_SYNC_TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("MODEL_SYNC_TEST_DATABASE_URL is not set")
	}

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/skeleton")); err != nil {
		t.Fatal(err)
	}

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	name := "model_sync_" + hex.EncodeToString(suffix)
	adminDB, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	if _, err := adminDB.Exec("create database " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = adminDB.Exec("drop database " + name + " with (force)") })

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	dbURL := u.String()

	// The copy has no .env, so the application runs as production and
	// migrations need --force.
	migrate := exec.Command("go", "run", ".", "migrate", "--force")
	migrate.Dir = dir
	migrate.Env = append(os.Environ(), "DATABASE_URL="+dbURL)
	if out, err := migrate.CombinedOutput(); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}

	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return app{dir: dir, dbURL: dbURL, db: conn}
}

func (a app) exec(t *testing.T, query string) {
	t.Helper()
	if _, err := a.db.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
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

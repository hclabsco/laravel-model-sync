// Package testapp copies a new Laravel Go application into a temporary
// directory and runs its real migrations on a fresh PostgreSQL database.
package testapp

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// App is a migrated copy of an application.
type App struct {
	Dir   string
	DBURL string
	DB    *sql.DB
	// Bin is the application built once per variant. Every copy of a variant
	// has the same source, and the commands read models from the working
	// directory, so one binary serves every copy.
	Bin string
}

var (
	buildMu  sync.Mutex
	binaries = map[string]string{}
)

// binary builds the application in dir once per variant.
func binary(t *testing.T, dir, variant string) string {
	t.Helper()
	buildMu.Lock()
	defer buildMu.Unlock()
	if bin, ok := binaries[variant]; ok {
		return bin
	}
	out, err := os.MkdirTemp("", "modelsync-app-")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(out, "app")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = dir
	if msg, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, msg)
	}
	binaries[variant] = bin

	return bin
}

// New copies the application in skeleton and migrates it. It needs
// MODEL_SYNC_TEST_DATABASE_URL, a PostgreSQL URL whose user may create
// databases. Without it the test skips, or fails when CI is set. Prepare runs
// on the copy before the migrations, for example to install a package; each
// distinct prepare needs its own variant name.
func New(t *testing.T, skeleton, variant string, prepare func(dir string)) App {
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
	if err := os.CopyFS(dir, os.DirFS(skeleton)); err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(dir)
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
	bin := binary(t, dir, variant)
	if out, err := Command(dir, dbURL, bin, "migrate", "--force").CombinedOutput(); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}

	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return App{Dir: dir, DBURL: dbURL, DB: conn, Bin: bin}
}

// Exec runs a statement on the application's database.
func (a App) Exec(t *testing.T, query string) {
	t.Helper()
	if _, err := a.DB.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// Command returns a command that runs in dir with DATABASE_URL set.
func Command(dir, dbURL, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL)

	return cmd
}

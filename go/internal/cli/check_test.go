package cli_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPassesOnANewApplication(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	code, out := a.run("check", "--dir", a.dir)

	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "1 model checked, no drift") {
		t.Errorf("output does not say there is no drift:\n%s", out)
	}
}

// models/user.go in the skeleton declares `type User struct` on line 11 and
// its Name field on line 13.
func TestCheckFailsAndPointsAtEachDrift(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "alter table users alter column name drop not null")
	a.exec(t, "alter table users add column slug varchar not null default ''")
	a.exec(t, "alter table users alter column slug drop default")

	code, out := a.run("check", "--dir", a.dir)

	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	for _, want := range []string{
		"models/user.go:13: error: User.Name is string but column users.name is nullable",
		"models/user.go:11: error: column users.slug is NOT NULL with no default",
		"1 model checked: 2 errors, 0 warnings",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCheckWarningsDoNotFail(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "alter table users add column nickname varchar null")

	code, out := a.run("check", "--dir", a.dir)

	if code != 0 {
		t.Fatalf("exit %d, want 0 for a warning only\n%s", code, out)
	}
	if !strings.Contains(out, "models/user.go:11: warn: column users.nickname has no field on User") {
		t.Errorf("output lacks the warning:\n%s", out)
	}
}

func TestCheckJSONListsDrifts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "alter table users drop column remember_token")

	code, out := a.run("check", "--dir", a.dir, "--json")

	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	var drifts []struct {
		Level, Kind, Model, Field, Column, File string
		Line                                    int
	}
	if err := json.Unmarshal([]byte(out), &drifts); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if len(drifts) != 1 || drifts[0].Kind != "missing_column" || drifts[0].Field != "RememberToken" ||
		drifts[0].File != "models/user.go" || drifts[0].Line != 17 {
		t.Errorf("got %+v, want one missing_column for User.RememberToken at models/user.go:17", drifts)
	}
}

func TestCheckWithoutADatabaseURLSaysSo(t *testing.T) {
	code, out := runWithoutDatabase("check", "--dir", "testdata/skeleton")

	if code != 2 || !strings.Contains(out, "DATABASE_URL") {
		t.Errorf("exit %d, want 2 and a message naming DATABASE_URL:\n%s", code, out)
	}
}

// The framework reads .env with quotes, ${VAR} references and inline
// comments; the tool must find the same DATABASE_URL.
func TestCheckReadsDotEnvAsTheFrameworkDoes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	u, err := url.Parse(a.dbURL)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	u.Path = "/${DB_NAME}"
	dotenv := "DB_NAME=" + name + "\nDATABASE_URL=\"" + strings.Replace(u.String(), "%7B", "{", 1) + "\" # local\n"
	dotenv = strings.Replace(dotenv, "%7D", "}", 1)
	if err := os.WriteFile(filepath.Join(a.dir, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatal(err)
	}

	code, out := runWithoutDatabase("check", "--dir", a.dir)

	if code != 0 || !strings.Contains(out, "no drift") {
		t.Errorf("exit %d, want 0 with DATABASE_URL from .env:\n%s", code, out)
	}
}

func TestCheckHelpExitsZero(t *testing.T) {
	if code, out := runWithoutDatabase("check", "--help"); code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
}

func TestCheckSaysPostgreSQLOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL=mysql://root@127.0.0.1/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runWithoutDatabase("check", "--dir", dir); code != 2 || !strings.Contains(out, "PostgreSQL") {
		t.Errorf("exit %d, want 2 and a PostgreSQL-only message:\n%s", code, out)
	}
}

// TestCheckFindsTheApplicationFromASubdirectory runs the command the way
// `go tool modelsync check` does from inside the models directory: like the
// go command, it walks up to the nearest go.mod.
func TestCheckFindsTheApplicationFromASubdirectory(t *testing.T) {
	a := newApp(t)
	t.Chdir(filepath.Join(a.dir, "models"))

	if code, out := a.run("check"); code != 0 || !strings.Contains(out, "1 model checked, no drift") {
		t.Errorf("check from models/: exit %d\n%s", code, out)
	}
	if code, out := a.run("check", "--dir", "."); code != 0 || !strings.Contains(out, "1 model checked, no drift") {
		t.Errorf("check --dir . from models/: exit %d\n%s", code, out)
	}
}

func TestCheckSaysWhenThereIsNoGoMod(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	code, out := runWithoutDatabase("check", "--dir", dir)

	if code != 2 || !strings.Contains(out, "no go.mod in "+dir+" or any directory above it") {
		t.Errorf("exit %d, want 2 and the missing go.mod:\n%s", code, out)
	}
}

// search.md: the database search engine stores a model's embedding in a
// nullable vector column named embedding, and the model needs no field for it.
func TestCheckLeavesTheSearchEmbeddingColumnToTheSearchEngine(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "create extension if not exists vector")
	a.exec(t, "alter table users add column embedding vector(3) null")
	user := filepath.Join(a.dir, "models", "user.go")
	src, err := os.ReadFile(user)
	if err != nil {
		t.Fatal(err)
	}
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "column users.embedding has no field on User") {
		t.Errorf("without SearchEmbeddingDimensions: exit %d, want 0 and the unread column\n%s", code, out)
	}

	src = append(src, "\nfunc (User) SearchEmbeddingDimensions() int { return 3 }\n"...)
	if err := os.WriteFile(user, src, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "1 model checked, no drift") {
		t.Errorf("with SearchEmbeddingDimensions: exit %d\n%s", code, out)
	}
}

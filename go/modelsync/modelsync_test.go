package modelsync_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/internal/testapp"
)

// install follows the README: it runs the README's `go get` line for the
// package, then lists the package in bootstrap/app.go. The module resolves to
// this checkout through a replace directive.
func install(t *testing.T) func(dir string) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var get []string
	for line := range strings.Lines(string(readme)) {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "go" && fields[1] == "get" && strings.HasPrefix(fields[2], module) {
			get = fields
			break
		}
	}
	if get == nil {
		t.Fatal("README has no `go get " + module + "...` line")
	}

	return func(dir string) {
		t.Helper()
		root, err := filepath.Abs("..")
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"go", "mod", "edit", "-replace", module + "=" + root},
			get,
		} {
			if out, err := testapp.Command(dir, "", args[0], args[1:]...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
		}

		path := filepath.Join(dir, "bootstrap", "app.go")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.Replace(string(src), "import (", "import (\n\t\""+module+"/modelsync\"", 1)
		s = strings.Replace(s, "return laravel.Options{", "return laravel.Options{\n\t\tPackages: []laravel.Package{modelsync.New()},", 1)
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const module = "github.com/hclabsco/laravel-model-sync/go"

func newApp(t *testing.T) testapp.App {
	return testapp.New(t, filepath.Join("..", "internal", "cli", "testdata", "skeleton"), "package", install(t))
}

// run runs a command through the built application, as `laravel <args>` does.
func run(a testapp.App, args ...string) (int, string) {
	cmd := testapp.Command(a.Dir, a.DBURL, a.Bin, args...)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		code = cmd.ProcessState.ExitCode()
	}

	return code, string(out)
}

func TestListShowsTheCommands(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	_, out := run(a, "list")

	for _, want := range []string{"modelsync:check", "modelsync:sync"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %s:\n%s", want, out)
		}
	}
}

func TestCheckCommandPassesOnANewApplication(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	code, out := run(a, "modelsync:check")

	if code != 0 || !strings.Contains(out, "1 model checked, no drift") {
		t.Errorf("exit %d, want 0 and no drift:\n%s", code, out)
	}
}

func TestCheckCommandFailsOnDrift(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.Exec(t, "alter table users alter column name drop not null")

	code, out := run(a, "modelsync:check")

	if code != 1 || !strings.Contains(out, "models/user.go:13: error: User.Name is string but column users.name is nullable") {
		t.Errorf("exit %d, want 1 and the drift at models/user.go:13:\n%s", code, out)
	}
}

func TestSyncCommandAddsAField(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.Exec(t, "alter table users add column phone varchar null")

	code, out := run(a, "modelsync:sync", "--table", "users")

	if code != 0 || !strings.Contains(out, "added 1 field to User in models/user.go: Phone") {
		t.Errorf("exit %d, want 0 and the added field:\n%s", code, out)
	}
	if code, out := run(a, "modelsync:check"); code != 0 {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
}

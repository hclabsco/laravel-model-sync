package load_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/load"
)

// The loader reads models from source, so it mirrors db.Fields instead of
// calling it. This test runs the framework's own db.Fields on the same structs
// and requires the same columns in the same order. When a new go.laravel.com
// release changes the rules, this test fails before a user sees wrong output.
func TestModelsMatchesTheFrameworksFields(t *testing.T) {
	models, err := load.Models(filepath.Join("testdata", "app"), "./models")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "app"))); err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	src.WriteString("package main\n\nimport (\n\t\"encoding/json\"\n\t\"os\"\n\t\"reflect\"\n\n\t\"go.laravel.com/db\"\n\n\t\"app/models\"\n)\n\n")
	src.WriteString("func main() {\n\tout := map[string][]string{}\n")
	for _, m := range models {
		src.WriteString("\tfor _, f := range db.Fields(reflect.TypeFor[models." + m.Name + "]()) {\n")
		src.WriteString("\t\tout[\"" + m.Name + "\"] = append(out[\"" + m.Name + "\"], f.Column)\n\t}\n")
	}
	src.WriteString("\t_ = json.NewEncoder(os.Stdout).Encode(out)\n}\n")
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "fields"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "fields", "main.go"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", "./cmd/fields")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go run: %v", err)
	}
	var framework map[string][]string
	if err := json.Unmarshal(out, &framework); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	for _, m := range models {
		var columns []string
		for _, f := range m.Fields {
			columns = append(columns, f.Column)
		}
		if !slices.Equal(columns, framework[m.Name]) {
			t.Errorf("%s columns\n loader:    %v\n db.Fields: %v", m.Name, columns, framework[m.Name])
		}
	}
}

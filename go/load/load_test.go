package load_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/compare"
	"github.com/hclabsco/laravel-model-sync/go/load"
)

func f(name, column, typ string, pointer, def bool) compare.Field {
	return compare.Field{Name: name, Column: column, Type: typ, Pointer: pointer, Default: def}
}

// The expected tables and columns follow the naming rules in Laravel Go's
// docs (models.md, "Table and column names"): snake case of the field name,
// a db tag overrides it, db:"-" and model-tagged fields are skipped, embedded
// structs contribute their fields, db:",embed" prefixes the outer name, and a
// TableName method overrides the plural snake-case table name.
var want = []compare.Model{
	{Name: "User", Table: "users", Fields: []compare.Field{
		f("ID", "id", "int", false, false),
		f("Name", "name", "string", false, false),
		f("Email", "email", "string", false, false),
		f("EmailVerifiedAt", "email_verified_at", "time", true, false),
		f("Password", "password", "string", false, false),
		f("RememberToken", "remember_token", "string", true, false),
		f("CreatedAt", "created_at", "time", false, false),
		f("UpdatedAt", "updated_at", "time", false, false),
	}},
	{Name: "Post", Table: "posts", Fields: []compare.Field{
		f("ID", "id", "int", false, false),
		f("UserID", "user_id", "int", false, false),
		f("Title", "title", "string", false, false),
		f("Body", "body", "string", true, false),
		f("GitHubLogin", "git_hub_login", "string", false, false),
		f("Token", "gh_token", "string", false, false),
		f("Status", "status", "string", false, true),
		f("CreatedAt", "created_at", "time", false, false),
		f("UpdatedAt", "updated_at", "time", false, false),
	}},
	{Name: "Comment", Table: "comments", Fields: []compare.Field{
		f("ID", "id", "int", false, false),
		f("PostID", "post_id", "int", false, false),
		f("Body", "body", "string", false, false),
	}},
	{Name: "Person", Table: "people_v2", Fields: []compare.Field{
		f("ID", "id", "uuid", false, false),
		f("Prefs", "prefs", "json", false, false),
		f("Secret", "secret", "encrypted", false, false),
		f("Amount", "total_amount", "int", false, false),
		f("Currency", "total_currency", "string", false, false),
		f("Price", "price", "unknown", false, false),
	}},
	{Name: "Category", Table: "categories", Fields: []compare.Field{
		f("ID", "id", "int", false, false),
		f("ParentID", "parent_id", "int", true, false),
		f("Data", "data", "bytes", false, false),
		f("Ratio", "ratio", "float", false, false),
		f("Active", "active", "bool", false, false),
		f("Rank", "rank", "int", false, false),
	}},
	{Name: "Invoice", Table: "invoices", Fields: []compare.Field{
		f("ID", "id", "uuid", false, false),
		f("Number", "number", "string", false, false),
		f("Subtotal", "subtotal", "decimal", false, false),
		f("Paid", "paid", "bool", false, true),
		f("DueOn", "due_on", "date", true, false),
		f("BilledFrom", "billed_from", "ip", true, false),
		f("Embedding", "embedding", "vector", false, false),
		f("CreatedAt", "created_at", "time", false, false),
		f("UpdatedAt", "updated_at", "time", false, false),
	}},
	{Name: "Role", Table: "roles", Fields: []compare.Field{
		f("ID", "id", "int", false, false),
		f("Name", "name", "string", false, false),
	}},
}

func TestModelsReadsTheFrameworksNamingRules(t *testing.T) {
	got, err := load.Models(filepath.Join("testdata", "app"), "./models")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(want) {
		t.Fatalf("got %d models %v, want %d", len(got), names(got), len(want))
	}
	for i, m := range got {
		w := want[i]
		if m.Name != w.Name || m.Table != w.Table {
			t.Errorf("model %d: got %s (%s), want %s (%s)", i, m.Name, m.Table, w.Name, w.Table)
		}
		if m.Line == 0 || filepath.Base(m.File) != "models.go" {
			t.Errorf("%s: position %s:%d, want models.go with a line", m.Name, m.File, m.Line)
		}
		stripped := make([]compare.Field, 0, len(m.Fields))
		for _, fl := range m.Fields {
			if fl.Line == 0 {
				t.Errorf("%s.%s has no line", m.Name, fl.Name)
			}
			fl.File, fl.Line = "", 0
			stripped = append(stripped, fl)
		}
		if !slices.Equal(stripped, w.Fields) {
			t.Errorf("%s fields\n got: %+v\nwant: %+v", m.Name, stripped, w.Fields)
		}
	}
}

func names(models []compare.Model) []string {
	out := make([]string, 0, len(models))
	for _, m := range models {
		out = append(out, m.Name)
	}

	return out
}

// A model with SearchEmbeddingDimensions leaves its embedding column to the
// search engine (search.md), so the loader marks it.
func TestModelsMarksModelsSearchedByMeaning(t *testing.T) {
	got, err := load.Models(filepath.Join("testdata", "app"), "./models")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got {
		if want := m.Name == "Comment"; m.SearchEmbedding != want {
			t.Errorf("%s: SearchEmbedding %v, want %v", m.Name, m.SearchEmbedding, want)
		}
	}
}

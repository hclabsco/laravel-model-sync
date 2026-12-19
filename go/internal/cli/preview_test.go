package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func messageApp(t *testing.T, fixtures ...string) app {
	t.Helper()
	a := newApp(t)
	a.exec(t, "create table messages (id bigint primary key)")
	for _, name := range fixtures {
		src, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.dir, "models", name), src, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func TestCheckIgnoresReplyPreviewWithoutATable(t *testing.T) {
	t.Parallel()
	a := messageApp(t, "preview.go")
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "2 models checked, no drift") {
		t.Fatalf("exit %d, want only User and Message checked\n%s", code, out)
	}

	a.exec(t, "create table message_reply_previews (id bigint primary key)")
	if code, out := a.run("check", "--dir", a.dir); code != 1 || !strings.Contains(out, "MessageReplyPreview.Body reads column message_reply_previews.body") {
		t.Fatalf("exit %d, want missing column on the existing table\n%s", code, out)
	}
}

func TestCheckStillReportsMissingTables(t *testing.T) {
	t.Parallel()
	a := messageApp(t, "preview.go", "persisted.go")
	a.exec(t, "create table threads (id bigint primary key)")
	code, out := a.run("check", "--dir", a.dir)
	for _, table := range []string{"summaries", "authors", "topics", "channels", "accounts", "labels", "comments", "readers", "editors", "reviewers"} {
		if code != 1 || !strings.Contains(out, "reads table "+table+", which does not exist") {
			t.Errorf("exit %d, want missing table %s\n%s", code, table, out)
		}
	}
}

func TestCheckKeepsModelQueriedInHandlers(t *testing.T) {
	t.Parallel()
	a := messageApp(t, "preview.go")
	const models = "package models\n" +
		"type Customer struct { ID int64 `json:\"id\"` }\n" +
		"type Order struct { ID int64; Customer *Customer `db:\"-\"` }\n"
	const handlers = `package handlers

import (
	"app/models"
	"go.laravel.com/model"
)

func Customers() {
	_ = model.Query[models.Customer]()
}
`
	if err := os.WriteFile(filepath.Join(a.dir, "models", "order.go"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.dir, "handlers", "customers.go"), []byte(handlers), 0o600); err != nil {
		t.Fatal(err)
	}
	a.exec(t, "create table orders (id bigint primary key)")
	code, out := a.run("check", "--dir", a.dir)
	if code != 1 || !strings.Contains(out, "model Customer reads table customers, which does not exist") || strings.Contains(out, "message_reply_previews") {
		t.Fatalf("exit %d, want only the missing customers table\n%s", code, out)
	}
}

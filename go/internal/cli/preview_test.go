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
	for _, table := range []string{"summaries", "authors", "topics", "channels", "accounts", "labels", "comments", "readers", "editors"} {
		if code != 1 || !strings.Contains(out, "reads table "+table+", which does not exist") {
			t.Errorf("exit %d, want missing table %s\n%s", code, table, out)
		}
	}
}

package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const ordersTable = `create table orders (
	id bigserial primary key,
	shop_id bigint not null,
	external_id varchar(64) not null,
	status varchar(32) not null default 'pending',
	total numeric(14, 2) not null,
	currency char(3) not null,
	buyer_note text null,
	paid_at timestamp null,
	raw jsonb not null,
	api_url varchar null,
	public_id uuid not null default gen_random_uuid(),
	ship_on date null,
	buyer_ip inet null,
	pickup_at time null,
	attachment bytea null,
	created_at timestamp null,
	updated_at timestamp null
)`

func TestSyncWritesAModelForANewTable(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, ordersTable)

	code, out := a.run("sync", "--dir", a.dir, "--table", "orders")
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "wrote models/order.go: Order with 17 fields for table orders") {
		t.Errorf("output does not name the file, model and field count:\n%s", out)
	}

	got, err := os.ReadFile(filepath.Join(a.dir, "models", "order.go"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/golden/order.go.golden")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("models/order.go\n got:\n%s\nwant:\n%s", got, want)
	}

	build(t, a.dir)
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "no drift") {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
}

func TestSyncAddsMissingFieldsAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "alter table users add column nickname varchar null")
	a.exec(t, "alter table users add column login_count integer not null default 0")

	code, out := a.run("sync", "--dir", a.dir, "--table", "users")
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "added 2 fields to User in models/user.go: Nickname, LoginCount") {
		t.Errorf("output does not list the added fields:\n%s", out)
	}

	src, err := os.ReadFile(filepath.Join(a.dir, "models", "user.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Nickname        *string    `json:\"nickname\"`",
		"LoginCount      int64      `json:\"login_count\" db:\",default\"`",
		"func (u User) AuthPassword() string {",
		"func CurrentUser(ctx context.Context) *User {",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("models/user.go lacks %q:\n%s", want, src)
		}
	}

	build(t, a.dir)
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "no drift") {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
	if code, out := a.run("sync", "--dir", a.dir, "--table", "users"); code != 0 || !strings.Contains(out, "already matches") {
		t.Errorf("second sync: exit %d, want 0 and nothing to add\n%s", code, out)
	}
}

func TestSyncUnknownTableFails(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	code, out := a.run("sync", "--dir", a.dir, "--table", "nope")

	if code != 2 || !strings.Contains(out, `table "nope" does not exist`) {
		t.Errorf("exit %d, want 2 and a message naming the table:\n%s", code, out)
	}
}

func build(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
}

func TestSyncSkipsAColumnWhoseFieldNameIsTaken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	path := filepath.Join(a.dir, "models", "user.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withField := strings.Replace(string(src), "\tUpdatedAt       time.Time  `json:\"updated_at\"`\n",
		"\tUpdatedAt       time.Time  `json:\"updated_at\"`\n\tNickname        string     `db:\"-\"`\n", 1)
	if err := os.WriteFile(path, []byte(withField), 0o644); err != nil {
		t.Fatal(err)
	}
	a.exec(t, "alter table users add column nickname varchar null")

	code, out := a.run("sync", "--dir", a.dir, "--table", "users")

	if code != 0 || !strings.Contains(out, "column users.nickname needs field User.Nickname, which already exists: add it by hand") {
		t.Errorf("exit %d, want 0 and the skipped column:\n%s", code, out)
	}
	build(t, a.dir)
}

func TestSyncLeavesNoCodeThatDoesNotCompile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// An enum type named like the table's model, as in models.md "Enum columns".
	if err := os.WriteFile(filepath.Join(a.dir, "models", "plan_type.go"), []byte("package models\n\ntype Plan string\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.exec(t, "create table plans (id bigserial primary key, name text not null)")

	code, out := a.run("sync", "--dir", a.dir, "--table", "plans")

	if code != 2 || !strings.Contains(out, "does not compile") {
		t.Errorf("exit %d, want 2 and a compile error:\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "models", "plan.go")); err == nil {
		t.Error("models/plan.go was left behind")
	}
	build(t, a.dir)
}

func TestSyncRefusesATableWithoutAnID(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "create table settings (key text not null, value text null)")

	code, out := a.run("sync", "--dir", a.dir, "--table", "settings")

	if code != 2 || !strings.Contains(out, "table settings has no id column") {
		t.Errorf("exit %d, want 2 and the missing id:\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "models", "setting.go")); err == nil {
		t.Error("models/setting.go was written")
	}
}

// The line_items table is the generated-column example in schema.md, with an
// identity key, which is not a generated column.
const lineItemsTable = `create table line_items (
	id bigint generated always as identity primary key,
	price integer not null,
	quantity integer not null,
	total integer generated always as (price * quantity) stored
)`

func TestSyncLeavesGeneratedColumnsOutOfANewModel(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, lineItemsTable)

	code, out := a.run("sync", "--dir", a.dir, "--table", "line_items")
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"models/line_item.go: column line_items.total is generated by the database, so it gets no field: model.Save writes every field and would fail; read it with a query of its own",
		"wrote models/line_item.go: LineItem with 3 fields for table line_items",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	src, err := os.ReadFile(filepath.Join(a.dir, "models", "line_item.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "Total") {
		t.Errorf("models/line_item.go has a field for the generated column:\n%s", src)
	}

	build(t, a.dir)
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "no drift") {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
}

func TestSyncDoesNotAddAGeneratedColumn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "alter table users add column nickname varchar null")
	a.exec(t, "alter table users add column handle varchar generated always as (lower(name)) stored")

	code, out := a.run("sync", "--dir", a.dir, "--table", "users")
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"models/user.go: column users.handle is generated by the database, so it gets no field: model.Save writes every field and would fail; read it with a query of its own",
		"added 1 field to User in models/user.go: Nickname",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	build(t, a.dir)
}

// documentsTable stores an embedding as search.md does (a nullable vector
// column) and case-insensitive text in citext. PostgreSQL reports both as
// USER-DEFINED.
const documentsTable = `create table documents (
	id bigserial primary key,
	title text not null,
	embedding vector(3) null,
	email citext not null,
	nick citext null
)`

func TestSyncWritesVectorAndCitextColumns(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.exec(t, "create extension if not exists vector")
	a.exec(t, "create extension if not exists citext")
	a.exec(t, documentsTable)

	code, out := a.run("sync", "--dir", a.dir, "--table", "documents")
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "wrote models/document.go: Document with 5 fields for table documents") {
		t.Errorf("output does not name the file, model and field count:\n%s", out)
	}
	got, err := os.ReadFile(filepath.Join(a.dir, "models", "document.go"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/golden/document.go.golden")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("models/document.go\n got:\n%s\nwant:\n%s", got, want)
	}

	build(t, a.dir)
	if code, out := a.run("check", "--dir", a.dir); code != 0 || !strings.Contains(out, "no drift") {
		t.Errorf("check after sync: exit %d\n%s", code, out)
	}
}

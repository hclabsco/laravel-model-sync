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
	if !strings.Contains(out, "wrote models/order.go: Order with 16 fields for table orders") {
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

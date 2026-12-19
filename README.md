# laravel-model-sync

Keeps Laravel Go model structs in step with the migrated database, and fails
CI when they drift. It also generates Laravel Go models from an existing
database, as `reliese/laravel` does for Eloquent.

- `laravel modelsync:check` fails CI when a model drifts from its table.
- `laravel modelsync:sync --table <name>` writes a new model or adds missing fields.

![A new migration adds two columns to users; modelsync:check fails, modelsync:sync adds the fields, and modelsync:check passes](demo/demo.gif)

PostgreSQL only for now. Tested with `go.laravel.com` v0.3.0, and every night
against the newest release. Laravel Rust support comes later, on the same
conformance vectors in `conformance/`.

## Install

As a Laravel Go package, so `laravel list` shows the commands:

```sh
go get github.com/hclabsco/laravel-model-sync/go/modelsync
```

```go
// bootstrap/app.go
import "github.com/hclabsco/laravel-model-sync/go/modelsync"

return laravel.Options{
	Packages: []laravel.Package{modelsync.New()},
	// ...
}
```

Then run `laravel modelsync:check` and `laravel modelsync:sync`.

Or as a Go tool, with no change to the application's Go code (`go.mod` gets a
`tool` line and may raise some `golang.org/x` versions). CI can run it without
building the application:

```sh
go get -tool github.com/hclabsco/laravel-model-sync/go/cmd/modelsync
go tool modelsync check
```

Both build with your application's own `go.laravel.com` version, so the naming
rules are the ones your models use at runtime. Both read model source, so run
them where the source is: on your machine and in CI, not in a production binary.

## Check

Run it after `go run . migrate`, from anywhere inside the application: like the
`go` command, it uses the nearest `go.mod` at or above the current directory
(or `--dir`). It reads `DATABASE_URL` from the environment, else from `.env`.

```console
$ laravel modelsync:check
models/user.go:13: error: User.Name is string but column users.name is nullable: make it a pointer, or the column NOT NULL
models/user.go:17: error: User.RememberToken reads column users.remember_token, which does not exist
models/user.go:11: warn: column users.phone has no field on User, so its value is never read
1 model checked: 2 errors, 1 warning
```

Exit codes: `0` no errors (warnings allowed), `1` errors, `2` could not run.
Through the package, a model file that does not compile stops the application
itself from building, so `laravel modelsync:check` exits 1 there; the Go tool
exits 2.
`--json` prints the drifts as JSON. `--models ./models` sets the package.

### In CI

Run the migrations on an empty database, then check. A job for GitHub Actions:

```yaml
models:
  runs-on: ubuntu-latest
  services:
    postgres:
      image: postgres:17
      env: { POSTGRES_PASSWORD: postgres }
      ports: ["5432:5432"]
      options: --health-cmd pg_isready --health-interval 2s --health-retries 15
  env:
    DATABASE_URL: postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable
  steps:
    - uses: actions/checkout@v4
    - uses: actions/setup-go@v5
      with: { go-version-file: go.mod }
    - run: go run . migrate --force
    - run: go run . modelsync:check # or: go tool modelsync check
```

## Sync

```console
$ laravel modelsync:sync --table users
added 1 field to User in models/user.go: Phone
```

Existing fields, tags and methods stay as they are; the file is formatted with
gofmt. A column whose field name the struct already uses is reported, not
added. A generated column (`StoredAs`, `VirtualAs`) gets no field, because
`model.Save` writes every field and the database refuses a write to it; read
its value with a query of its own. A pgvector column becomes a `db.Vector`
kept out of JSON, and a `citext` column a `string`. If the
models would not compile after a sync, the files are put back and the command
exits 2.

## What counts as a model

An exported struct in the models package (`--models`, default `./models`) with
an `ID` field or a `TableName() string` method, as Laravel Go defines a model.
A join-row type, a struct with a `model:"join"` field, is not a model of its
own. Tables are read from the database's current schema (the first schema on
`search_path`). PostgreSQL only.

An in-memory reply preview can also have an `ID`. When its inferred table
is absent, `check` skips a plain struct whose fields all have JSON tags if
other structs in the package reference it only through `db:"-"` fields.
Methods, embedded fields, and database or relationship tags keep it in the
check. Before skipping a candidate, the loader scans the application's
buildable packages (`./...`). A mapped field, generic type argument such
as `model.Query[T]`, or a value passed directly to a `reflect` function
keeps the type in the check. If the scan fails, the missing table still
produces an error. For uses outside the module or excluded by build tags,
give the model a `TableName()` method to make it explicit.

## What counts as drift

| Kind | Level |
|---|---|
| Model table does not exist | error |
| Field reads a column that does not exist | error |
| Nullable column into a non-pointer field | error |
| Column type the field type cannot hold | error |
| NOT NULL column without default and no field | error |
| Column with no field (except a generated column, and the `embedding` column of a model with `SearchEmbeddingDimensions`) | warn |
| `default` tag but the column has no default | warn |
| Field type the tool does not know | warn |
| Field reads a generated column, so `model.Save` fails | warn |

Names follow the framework's own rules (`db.TableName`, `db.ColumnName`,
`db.Fields`), so embedded structs, `db:"-"` and `db:",embed"` work as at
runtime.

## License

MIT

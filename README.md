# laravel-model-sync

Keeps Laravel Go model structs in step with the migrated database.

- `go tool modelsync check` fails CI when a model drifts from its table.
- `go tool modelsync sync --table <name>` writes a new model or adds missing fields.

PostgreSQL only for now. Laravel Rust support comes later, on the same
conformance vectors in `conformance/`.

## Install

Add it as a tool of your application, one line:

```sh
go get -tool github.com/hclabsco/laravel-model-sync/go/cmd/modelsync
```

Then run `go tool modelsync check` and `go tool modelsync sync`. The tool
builds with your application's own `go.laravel.com` version, so its naming
rules are the ones your models use at runtime.

## Check

Run it from the application root after `go run . migrate`. It reads
`DATABASE_URL` from the environment, else from `.env`.

```console
$ go tool modelsync check
models/user.go:13: error: User.Name is string but column users.name is nullable: make it a pointer, or the column NOT NULL
models/user.go:17: error: User.RememberToken reads column users.remember_token, which does not exist
models/user.go:11: warn: column users.phone has no field on User, so its value is never read
1 model checked: 2 errors, 1 warning
```

Exit codes: `0` no errors (warnings allowed), `1` errors, `2` could not run.
`--json` prints the drifts as JSON. `--models ./models` sets the package.

## Sync

```console
$ go tool modelsync sync --table users
added 1 field to User in models/user.go: Phone
```

Existing fields, tags and methods stay as they are.

## What counts as drift

| Kind | Level |
|---|---|
| Model table does not exist | error |
| Field reads a column that does not exist | error |
| Nullable column into a non-pointer field | error |
| Column type the field type cannot hold | error |
| NOT NULL column without default and no field | error |
| Column with no field | warn |
| `default` tag but the column has no default | warn |
| Field type the tool does not know | warn |

Names follow the framework's own rules (`db.TableName`, `db.ColumnName`,
`db.Fields`), so embedded structs, `db:"-"` and `db:",embed"` work as at
runtime.

## License

MIT

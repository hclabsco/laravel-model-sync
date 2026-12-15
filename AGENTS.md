# laravel-model-sync

CLI that checks and syncs Laravel Go model structs against a migrated
PostgreSQL schema. Go module in `go/`; shared test cases in `conformance/`.

## Commands

From `go/`:

```sh
docker run -d --name model-sync-pg -e POSTGRES_USER=msync -e POSTGRES_PASSWORD=msync \
  -e POSTGRES_DB=msync -p 127.0.0.1:55461:5432 --tmpfs /var/lib/postgresql/data pgvector/pgvector:pg17
export MODEL_SYNC_TEST_DATABASE_URL='postgres://msync:msync@127.0.0.1:55461/msync?sslmode=disable'
gofmt -l . | grep -v testdata; go vet ./... && go test ./...
```

Without the variable the database tests skip locally and fail in CI.

## Rules

- TDD. Expected values come from a hand-written literal, a conformance vector
  or a golden file written by hand, never from running the tool.
- A new drift rule starts as a vector in `conformance/vectors/`; every
  language port must pass all vectors.
- Names come from the framework's exported `db.TableName` and
  `db.ColumnName`. The loader reads source, so it mirrors the `db.Fields`
  rules; `load/fields_oracle_test.go` runs the real `db.Fields` on the same
  structs and must stay green. Add a struct there for each new rule.
- `internal/cli/testdata/skeleton` is a fresh Laravel Go app. Refresh it from
  a new `laravel new --go` app; keep out `node_modules`, `.env`, binaries.
- The daily CI run moves to the newest `go.laravel.com`; a red run there means
  the framework changed a rule we mirror.
- `demo/demo.gif` is a real run recorded with `vhs demo/demo.tape`; the tape
  header says how to prepare the demo application. Record it again when the
  command output changes.

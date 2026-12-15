// Package pgschema reads table columns from a PostgreSQL database.
package pgschema

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// columnsQuery lists every column of the current schema. A column has a
// default when it declares one, or when the database fills it (identity and
// generated columns). A generated column is also marked as such.
const columnsQuery = `
select table_name, column_name, data_type, is_nullable = 'YES',
       column_default is not null or is_identity = 'YES' or is_generated <> 'NEVER',
       is_generated <> 'NEVER', udt_name
from information_schema.columns
where table_schema = current_schema()
order by table_name, ordinal_position`

// Tables reads the columns of every table in the database at url, keyed by
// table name, in column order.
func Tables(ctx context.Context, url string) (map[string][]compare.Column, error) {
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	defer conn.Close()

	rows, err := conn.QueryContext(ctx, columnsQuery)
	if err != nil {
		return nil, fmt.Errorf("read columns: %w", err)
	}
	defer rows.Close()

	tables := map[string][]compare.Column{}
	for rows.Next() {
		var table string
		var c compare.Column
		if err := rows.Scan(&table, &c.Name, &c.DataType, &c.Nullable, &c.HasDefault, &c.Generated, &c.UDTName); err != nil {
			return nil, fmt.Errorf("read columns: %w", err)
		}
		tables[table] = append(tables[table], c)
	}

	return tables, rows.Err()
}

package cli

import (
	"context"
	"fmt"
	"io"
)

func syncTable(ctx context.Context, args []string, env func(string) string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "modelsync: sync is not implemented yet")

	return 2
}

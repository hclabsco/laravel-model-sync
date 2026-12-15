package cli

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// databaseURL returns DATABASE_URL from the environment, or from the
// application's .env file as the framework reads it.
func databaseURL(dir string, env func(string) string) (string, error) {
	if url := env("DATABASE_URL"); url != "" {
		return url, nil
	}
	if url := dotenvValue(filepath.Join(dir, ".env"), "DATABASE_URL"); url != "" {
		return url, nil
	}

	return "", errors.New("DATABASE_URL is not set: export it, or add it to the application's .env, pointing at a database your migrations have run on")
}

// dotenvValue reads one KEY=value line from a .env file. It returns "" when
// the file or the key is missing.
func dotenvValue(path, key string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		line = strings.TrimPrefix(line, "export ")
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}

		return value
	}

	return ""
}

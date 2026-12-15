package cli

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/config"
)

// databaseURL returns DATABASE_URL from env, or from the application's
// environment as the framework reads it: the process environment, then the
// .env file in dir with its quotes, ${VAR} references and comments.
func databaseURL(dir string, env func(string) string) (string, error) {
	url := env("DATABASE_URL")
	if url == "" {
		url, _ = config.ReadEnv(dir).Lookup("DATABASE_URL")
	}
	if url == "" {
		return "", errors.New("DATABASE_URL is not set: export it, or add it to the application's .env, pointing at a database your migrations have run on")
	}
	if scheme, _, ok := strings.Cut(url, "://"); ok && scheme != "postgres" && scheme != "postgresql" {
		return "", fmt.Errorf("DATABASE_URL is a %s URL, but modelsync reads PostgreSQL only", scheme)
	}

	return url, nil
}

#!/usr/bin/env bash
# Puts the demo application back where the GIF starts: every migration of a
# new application has run, and a new migration that adds two columns to users
# is written but not run yet. Run it inside the application, which must be a
# git repository with the package installed and committed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
name=2026_12_16_090000_add_phone_to_users_table

git checkout -q -- .
git clean -qfd
laravel migrate:fresh --force >/dev/null
cp "$here/add_phone_to_users_table.go.txt" "database/migrations/$name.go"
sed -i "s#^}\$#\t{Name: \"$name\", Run: addPhoneToUsersTable},\n}#" database/migrations/migrations.go

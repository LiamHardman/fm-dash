#!/bin/sh
# Fails when a Go function is unreachable from the API server or its commands.
# Helpers that only tests need belong in a _test.go file.
set -eu
cd "$(dirname "$0")/../src/api"

# internal/synthplayers generates test fixtures, so only tests reach most of it.
dead=$(go run golang.org/x/tools/cmd/deadcode@v0.47.0 ./... | grep -v '^internal/synthplayers/' || true)
if [ -n "$dead" ]; then
  echo "Unreachable Go functions (delete them, or move test helpers to a _test.go file):"
  echo "$dead"
  exit 1
fi
echo "No dead Go code."

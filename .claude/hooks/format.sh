#!/usr/bin/env bash
# PostToolUse hook for Edit/Write. Formats edited Go files with gofmt, and
# edited web files with the project's own Prettier when the web app has one,
# so every diff a human reviews is already formatted.
set -u

file=$(jq -r '.tool_input.file_path // empty' 2>/dev/null)
[ -n "$file" ] && [ -f "$file" ] || exit 0

case "$file" in
*.go)
	command -v gofmt >/dev/null || exit 0
	out=$(gofmt -w "$file" 2>&1) || { echo "gofmt failed on $file: $out" >&2; exit 2; }
	;;
*.ts | *.tsx | *.js | *.jsx | *.css | *.json)
	dir=$(dirname "$file")
	while [ "$dir" != "/" ] && [ ! -x "$dir/node_modules/.bin/prettier" ]; do dir=$(dirname "$dir"); done
	[ -x "$dir/node_modules/.bin/prettier" ] || exit 0
	out=$("$dir/node_modules/.bin/prettier" --write "$file" 2>&1) || { echo "prettier failed on $file: $out" >&2; exit 2; }
	;;
esac
exit 0

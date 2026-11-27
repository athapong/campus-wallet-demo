#!/usr/bin/env bash
# PostToolUse hook for Edit/Write. Formats edited Go files with gofmt.
set -u

file=$(jq -r '.tool_input.file_path // empty' 2>/dev/null)
case "$file" in
*.go) ;;
*) exit 0 ;;
esac
[ -f "$file" ] || exit 0
command -v gofmt >/dev/null || exit 0

if ! out=$(gofmt -w "$file" 2>&1); then
	echo "gofmt failed on $file: $out" >&2
	exit 2
fi
exit 0

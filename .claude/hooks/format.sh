#!/usr/bin/env bash
# PostToolUse hook for Edit/Write. Formats edited Go files with gofmt and
# edited Dart files with dart format, so every diff a human reviews is
# already formatted.
set -u

file=$(jq -r '.tool_input.file_path // empty' 2>/dev/null)
[ -n "$file" ] && [ -f "$file" ] || exit 0

case "$file" in
*.go)
	command -v gofmt >/dev/null || exit 0
	out=$(gofmt -w "$file" 2>&1) || { echo "gofmt failed on $file: $out" >&2; exit 2; }
	;;
*.dart)
	command -v dart >/dev/null || exit 0
	out=$(dart format "$file" 2>&1) || { echo "dart format failed on $file: $out" >&2; exit 2; }
	;;
esac
exit 0

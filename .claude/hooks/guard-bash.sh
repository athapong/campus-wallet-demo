#!/usr/bin/env bash
# PreToolUse hook for Bash. Blocks the steps that belong to a human gate
# (see CLAUDE.md): merging PRs, force-pushing, and pushing to main.
# Exit code 2 blocks the call and shows stderr to the agent.
set -u

cmd=$(jq -r '.tool_input.command // empty' 2>/dev/null)
[ -z "$cmd" ] && exit 0
cmd=$(printf '%s' "$cmd" | tr '\n' ' ')

block() {
	echo "Blocked by project hook: $1 needs a human (Gate 2 in CLAUDE.md)." >&2
	exit 2
}

has() { printf '%s' "$cmd" | grep -Eq "$1"; }

has '(^|[;&|(`[:space:]])gh[[:space:]]+pr[[:space:]]+merge' && block "merging a pull request"
has 'gh[[:space:]]+api[^;&|]*/merge([^[:alnum:]_-]|$)' && block "merging a pull request through the API"

if has 'git[[:space:]]+push'; then
	has 'git[[:space:]]+push[^;&|]*[[:space:]]--force([[:space:]=]|$)' && block "force-pushing"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]-[[:alpha:]]*f[[:alpha:]]*([[:space:]]|$)' && block "force-pushing"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]\+[^[:space:]]' && block "force-pushing with a + refspec"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]([^[:space:]]*:)?(refs/heads/)?(main|master)([[:space:]]|$)' && block "pushing to main"
fi

exit 0

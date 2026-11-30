#!/usr/bin/env bash
# PreToolUse hook for Bash. Blocks the steps that belong to a human gate
# (see CLAUDE.md): merging PRs, force-pushing and pushing to main. Also blocks
# force-adding ignored files, so .env.local cannot be committed by accident.
# Exit code 2 blocks the call and shows stderr to the agent.
set -u

cmd=$(jq -r '.tool_input.command // empty' 2>/dev/null)
[ -z "$cmd" ] && exit 0
cmd=$(printf '%s' "$cmd" | tr '\n' ' ')

block() {
	echo "Blocked by project hook: $1. See CLAUDE.md." >&2
	exit 2
}

has() { printf '%s' "$cmd" | grep -Eq "$1"; }

has '(^|[;&|(`[:space:]])gh[[:space:]]+pr[[:space:]]+merge' && block "merging a pull request needs a human (Gate 2)"
has 'gh[[:space:]]+api[^;&|]*/merge([^[:alnum:]_-]|$)' && block "merging a pull request needs a human (Gate 2)"
has '(^|[;&|(`[:space:]])gh[[:space:]]+pr[[:space:]]+ready' && block "marking a PR ready for review needs a human (Gate 2)"
if has '(^|[;&|(`[:space:]])gh[[:space:]]+pr[[:space:]]+create'; then
	has 'gh[[:space:]]+pr[[:space:]]+create[^;&|]*[[:space:]](--draft|-d)([[:space:]=]|$)' || block "open every PR as a draft: gh pr create --draft"
fi

if has 'git[[:space:]]+push'; then
	has 'git[[:space:]]+push[^;&|]*[[:space:]]--force([[:space:]=]|$)' && block "force-pushing needs a human"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]-[[:alpha:]]*f[[:alpha:]]*([[:space:]]|$)' && block "force-pushing needs a human"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]\+[^[:space:]]' && block "force-pushing with a + refspec needs a human"
	has 'git[[:space:]]+push[^;&|]*[[:space:]]([^[:space:]]*:)?(refs/heads/)?(main|master)([[:space:]]|$)' && block "pushing to main needs a human"
fi

if has 'git[[:space:]]+add'; then
	has 'git[[:space:]]+add[^;&|]*[[:space:]](--force|-[[:alpha:]]*f[[:alpha:]]*)([[:space:]]|$)' && block "force-adding ignored files is not allowed (secrets live in .env.local)"
	has 'git[[:space:]]+add[^;&|]*[[:space:]][^[:space:]]*\.env(\.local)?([[:space:]]|$)' && block "adding .env or .env.local is not allowed (secrets live in .env.local)"
fi

exit 0

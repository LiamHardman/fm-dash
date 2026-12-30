#!/usr/bin/env bash
# Runs the /dependabot skill (Dependabot PRs and code scanning alerts) unattended, from cron.
# Logs to ~/.local/state/fm-dash-dependabot.
set -euo pipefail

export PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin"
export GOEXPERIMENT=jsonv2

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
state="$HOME/.local/state/fm-dash-dependabot"
work="$HOME/.cache/fm-dash-dependabot"
mkdir -p "$state" "$work"
cd "$repo"

# Optional: CLAUDE_CODE_OAUTH_TOKEN=... from `claude setup-token`, which outlasts a normal sign-in.
env_file="$HOME/.config/fm-dash-dependabot/env"
if [ -f "$env_file" ]; then
  set -a
  # shellcheck source=/dev/null
  . "$env_file"
  set +a
fi

exec 9>"$state/lock"
flock -n 9 || { echo "Another run is in progress."; exit 0; }

log="$state/$(date +%Y-%m-%d_%H%M%S).log"
exec > >(tee -a "$log") 2>&1
find "$state" -name '*.log' -mtime +180 -delete

# Don't start Claude when there is nothing to do.
count="$(gh pr list --author app/dependabot --state open --base main --json number --jq length)"
alerts="$(node scripts/code-scanning.mjs count)"
echo "$(date -Is) open Dependabot PRs: $count, code scanning alerts: $alerts"
[ "$((count + alerts))" -gt 0 ] || exit 0

# dontAsk refuses anything not listed here instead of waiting for an answer.
timeout 3h claude -p "/dependabot" \
  --permission-mode dontAsk \
  --add-dir "$work" \
  --allowedTools \
    "Read" "Edit" "Write" "Glob" "Grep" \
    "Bash(git *)" "Bash(cd *)" "Bash(npm *)" "Bash(npx biome *)" "Bash(node scripts/*)" \
    "Bash(go *)" "Bash(golangci-lint *)" "Bash(./scripts/check-dead-go.sh)" "Bash(docker build *)" \
    "Bash(docker rmi fm-dash-dependabot-check*)" \
    "Bash(gh pr list *)" "Bash(gh pr view *)" "Bash(gh pr diff *)" "Bash(gh pr checks *)" \
    "Bash(gh run list *)" "Bash(gh run view *)" "Bash(gh run watch *)" \
    "Bash(ls *)" "Bash(cat *)" "Bash(head *)" "Bash(tail *)" "Bash(grep *)" "Bash(echo *)" \
  --disallowedTools "Bash(git push --force*)" "Bash(git push -f*)" "Bash(git push --no-verify*)"
echo "$(date -Is) finished"

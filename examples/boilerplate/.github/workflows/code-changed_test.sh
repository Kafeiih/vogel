#!/usr/bin/env bash
# Tests code-changed.sh. The CI workflow runs it before trusting the script to
# skip the required checks on a documentation-only pull request.
#
# Runs in vogel's CI and as is in a generated repository.
# Usage: .github/workflows/code-changed_test.sh
set -euo pipefail

script="$(dirname "${BASH_SOURCE[0]}")/code-changed.sh"
failures=0

check() {
  local want="$1" name="$2" input="$3" got
  got="$(printf '%s' "$input" | "$script")"
  if [ "$got" != "$want" ]; then
    echo "FAIL: $name: got $got, want $want"
    failures=$((failures + 1))
  fi
}

check false "root Markdown" $'README.md\nCHANGELOG.md\n'
check false "nested Markdown" $'deploy/RUNBOOK.md\n'
check false "docs tree" $'docs/WIRING.md\ndocs/security/diagram.svg\n'
check false ".atl tree" $'.atl/skill-registry.json\n'
check true "Go file" $'logger/logger.go\n'
check true "docs plus code" $'docs/WIRING.md\ninternal/application/jobs/job.go\n'
check true "workflow file" $'.github/workflows/ci.yaml\n'
check true "Markdown-like name that is not .md" $'docs.go\nREADME.md.tmpl\n'
check true "docs prefix outside docs/" $'docsite/index.html\n'
check true "code file moved into docs/, both paths listed" $'logger/logger.go\ndocs/logger.go\n'
check false "last line without newline" 'README.md'
check true "last code line without newline" $'README.md\nmain.go'
check true "deleted Go file" $'internal/old.go\n'
check true "go.sum alone" $'go.sum\n'
check true "OpenAPI spec" $'api/openapi.yaml\n'
check true "SQL migration" $'migrations/001_x.sql\n'
check false "docs path with spaces" $'docs/my notes.md\n'
check true "CRLF line ending" $'README.md\r\n'
check true "empty diff" ''
check true "blank lines only" $'\n\n'

if [ "$failures" -gt 0 ]; then
  exit 1
fi
echo "code-changed.sh: OK"

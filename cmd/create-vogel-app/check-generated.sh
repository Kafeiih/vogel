#!/usr/bin/env bash
# Generates projects from this checkout's examples/boilerplate with
# create-vogel-app, one per component combination, and checks that each one
# builds, vets (integration tag included), regenerates its OpenAPI server
# code unchanged, passes its unit tests and renders its compose files. A
# component marker placed wrong in the boilerplate breaks one of these
# combinations, so CI runs this on every change.
#
# Usage: cmd/create-vogel-app/check-generated.sh   (from the repository root)
# Needs: go, docker (compose config only, no containers), network for
# `go mod tidy`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

go build -o "$WORK/create-vogel-app" "$ROOT/cmd/create-vogel-app"

# name|flags
combos=(
	"all|"
	"minimal|--without worker --without cerbos --without storage --without tracing"
	"no-worker|--without worker"
	"no-notification|--without notification"
	"no-cerbos|--without cerbos"
	"no-storage|--without storage"
	"no-tracing|--without tracing"
	"bpms|--with bpms"
	"bpms-lean|--with bpms --without notification --without cerbos --without tracing"
	"monorepo|--subdir services/api"
	"oidc|--auth oidc"
	"oidc-lean|--auth oidc --without worker --without cerbos --without storage --without tracing"
	"oidc-bpms|--auth oidc --with bpms"
	"local|--auth oidc --authz local"
	"local-zitadel|--authz local"
	"local-lean|--auth oidc --authz local --without worker --without storage --without tracing"
	"local-bpms|--auth oidc --authz local --with bpms"
)

# --authz local replaces the bundled PDP, so keeping it must be refused.
if (cd "$WORK" && ./create-vogel-app --from "$ROOT" --yes --owner ci --no-git --authz local --with cerbos svc-refused >"$WORK/refused.log" 2>&1); then
	echo "FAIL: --authz local --with cerbos was accepted" >&2
	exit 1
fi

for combo in "${combos[@]}"; do
	name="svc-${combo%%|*}"
	read -r -a flags <<<"${combo#*|}"
	echo "==> $name ${flags[*]:-}"
	if ! (cd "$WORK" && ./create-vogel-app --from "$ROOT" --yes --owner ci --no-git "${flags[@]}" "$name" >"$WORK/$name.log" 2>&1); then
		cat "$WORK/$name.log" >&2
		exit 1
	fi
	# With --subdir the service sits at <name>/<subdir> and its workflows
	# moved to <name>/.github.
	dir="$name"
	if [[ " ${flags[*]:-} " == *" --subdir services/api "* ]]; then
		dir="$name/services/api"
		for f in .github/workflows/api-ci.yaml .github/workflows/api-release.yaml .github/dependabot.yml; do
			if [ ! -f "$WORK/$name/$f" ]; then
				echo "FAIL: $name: $f was not written at the repository root" >&2
				exit 1
			fi
		done
	fi
	(
		cd "$WORK/$dir"
		go build ./...
		go vet ./...
		go vet -tags=integration ./...
		# The committed server code must be what go generate produces from the
		# project's own api/openapi.yaml, with the component markers stripped.
		before="$(find . -type f -exec sha256sum {} + | sort)"
		go generate ./...
		if [ "$before" != "$(find . -type f -exec sha256sum {} + | sort)" ]; then
			echo "FAIL: $name: go generate changed the generated project" >&2
			exit 1
		fi
		if ! go test ./... >"$WORK/$name.test.log" 2>&1; then
			cat "$WORK/$name.test.log" >&2
			exit 1
		fi
		{
			echo "APP_VERSION=0.0.0"
			echo "DB_HOST=postgres"
			echo "DB_NAME=db"
			echo "APP_MIGRATOR_PASSWORD=x"
			echo "APP_RUNTIME_PASSWORD=x"
			if [[ " ${flags[*]:-} " != *" --authz local "* ]]; then
				echo "CERBOS_HOST=cerbos:3593"
				echo "CERBOS_PLAINTEXT=true"
			fi
		} >deploy/.env
		docker compose -f deploy/docker-compose.yaml config -q
		docker compose -f deploy/docker-compose.yaml --profile bundled-db --profile tools config -q
		docker compose -f deploy/docker-compose.developer.yaml config -q
		if grep -rIlE 'vogel:(component [a-z]+|only) (begin|end)|vogel:slot' . >/dev/null; then
			echo "FAIL: $name still has marker lines" >&2
			exit 1
		fi
		# A project wired to the generic OIDC adapter must carry nothing of
		# Zitadel or of an institution: not in code, env files, docs or, once
		# tidied, go.mod and go.sum (so no file is excluded).
		if [[ " ${flags[*]:-} " == *" --auth oidc "* ]] && grep -rIiE 'zitadel|\.gob\b|gob\.cl|institu|slep' . ; then
			echo "FAIL: $name (--auth oidc) still carries Zitadel or institutional traces in the lines above" >&2
			exit 1
		fi
		# A project with the local authorization adapter carries nothing of
		# Cerbos either: no service, image, variable, policy directory or doc.
		# Only go.sum may still name its modules.
		if [[ " ${flags[*]:-} " == *" --authz local "* ]]; then
			if [ -e cerbos ] || grep -rIi --exclude=go.sum cerbos . ; then
				echo "FAIL: $name (--authz local) still carries Cerbos in the lines above" >&2
				exit 1
			fi
		fi
	)
	echo "    ok"
done
echo "check-generated: all combinations OK"

# Feature: create-vogel-app upgrade — bring template changes into an existing service

Locator: `odd/tasks/upgrade.md` (tracked) · Engram topic `odd/upgrade/tasks`
Branch `feat/upgrade` (from origin/master c54997c). Delivery: ask-on-risk. Runner: `go test ./... -race`, `golangci-lint run`, `cmd/create-vogel-app/check-generated.sh`.
Second half (create-bluprint-app upgrade, delegating the API here) lives in the bluprint repo, after this ships.

## Specs
- S1 Command. `create-vogel-app upgrade` updates the service in `--dir` (default `.`) from the template release recorded in its `vogel.json` to the target release: the release the command runs at, or `--version vX.Y.Z`. As proposed to the user: "Genera la plantilla vieja y la nueva en carpetas temporales y aplica la diferencia" … "Deja los conflictos marcados para resolver a mano y actualiza `vogel.json`" … "Nunca hace commit: el resultado queda en tu árbol de trabajo para que lo revises."
- S2 Merge rules, per file of the regenerated old and new templates (generated with the recorded options: name, owner, module, subdir, auth, authz, exactly the recorded components; tidy like a real generation):
  - unchanged between old and new: untouched;
  - changed, and the service's copy equals the old one: replaced by the new one;
  - changed, and the service's copy equals the new one: untouched;
  - changed on both sides, text: three-way merge (`git merge-file`), conflicts left marked `<<<<<<< actual` / `>>>>>>> vX.Y.Z`; binary: left as is, reported as a conflict;
  - added by the new template: written if absent; equal: untouched; different: conflict;
  - removed by the new template: deleted if equal to the old one, otherwise kept and reported;
  - deleted from the service: left deleted, reported;
  - files only in the service: untouched. Executable bits follow the new template.
- S3 Monorepo. With `subdir` in `vogel.json`, the templates are generated in monorepo mode and merged at the repository root, so the workflows and `dependabot.yml` the template keeps in the root `.github` are upgraded too.
- S4 Safety. Refuses when the git worktree has uncommitted changes (the user reviews the upgrade as a diff and can discard it), when the target is not newer than the recorded version, and when `vogel.json` is missing or invalid. Nothing is committed, pushed or fetched beyond the two template tarballs.
- S5 Projects generated before `vogel.json` (assumption, phase 1): no inference of options; the error explains how to write `vogel.json` by hand (fields, README section) and names the version found in the history when it can: the first commit's message `chore: scaffold <name> from vogel vX.Y.Z` (standalone) or the vogel require of `go.mod` in its first commit (monorepo).
- S6 Output: lists updated, merged, added, removed files, and every conflict or kept file, then the next steps (resolve conflicts, `go mod tidy`, build and test, review `git diff`). Exit 1 when conflicts remain.
- S7 Docs: `--help` usage for the subcommand, README «Con qué se generó» points at the command, CHANGELOG `[Unreleased]` (Spanish, existing style). `upgrade` becomes a reserved word, not usable as a project name.

## Tasks
| ID | Specs | Route | Status | Commit |
|---|---|---|---|---|
| T1 | S2, S3, S4 (engine) | inline (no writer reason: one unit) | done | 62e1f49 |
| T2 | S1, S5, S6, S7 (CLI, history hint, docs) | inline | done, verified | 17da602, fix below |
| T3 | release v0.35.0 | inline | done | PR #275, #276, tag v0.35.0 |

## Log
- L1 (2026-12-20): "- debemos evaluar el sistema de update para bluprint y vogel de los proyectos antiguos"; after the proposal ("¿Arranco con la parte de vogel?"): "ya...".
- L2: Design: per-file three-way merge with `git merge-file` instead of `git apply --3way` on a diff, which needs the old template's blobs in the service's object store and fails for files the service changed. Pristine templates come from `scaffold.Generate` itself (same code path as a real generation), so they match byte for byte. Forecast ~600 authored lines. Risk: item 1 (writes and deletes files in the user's worktree; guarded by the clean-worktree check) → independent verifier at the end.
- L3: T1 written before its tests (no RED observed); compensated with mutation checks: disabling the binary rule fails the test; keeping-a-dropped-file rule was NOT caught at first, assertion added, mutation now fails. Deleted-locally reported only when the template changed the file (unchanged deletions are noise). New components: template default; recorded ones forced; old deselected ones forced off.
- L4: T2 RED observed (printUpgrade undefined), GREEN. Checks: scaffold + CLI tests, root suite -race, golangci 0 issues, check-generated all OK. E2E with real releases: v0.33.0 → v0.34.0 standalone (README local edit merged, tidy/build/tests pass, result equals fresh v0.34.0 except the local line) and monorepo services/api (identical to fresh v0.34.0). Next: independent verifier (risk item 1), then review, PR, release v0.35.0.
- L5: Independent verifier (sonnet): S1, S3, S5, S6, S7 PASS; S2/S4 PARTIAL with one blocker: B1 the upgrade followed symlinks and overwrote files outside the repository (probe: tracked symlink cmd/api/main.go -> ../outside_main.go; upgrade reported "updated" and changed the outside file). Fix: plainPath (Lstat per component) — a symlink, a non-directory parent or a directory where the template has a file is reported as a conflict and never written; also covers note 6 (directory aborted the upgrade). Note 2: CLI now says a runtime failure may have left a partial upgrade and how to undo it. Regression test TestUpgradeNeverWritesThroughSymlinksOrOverDirectories (RED observed: "is a directory"), recheck of the verifier's probe: outside file md5 unchanged, outside dir empty, 3 conflicts, exit 1. Not taken (by design/spec): guard ignores ignored/skip-worktree files (harmless: only replaced when equal to the old template), exec bits reset silently, CRLF whole-file conflicts, vogel.json always replaced.
- L6: Gentle AI review (risk, reliability lenses) approved over c54997c..6dac4c4, acknowledged review-3ca550db82d15591. Next: user OK for push, PR and release v0.35.0 (T3).
- L7 (2026-12-20): Released: PR #275 (feature) and #276 (release) merged, tag v0.35.0 on e6720eb, release run green, module resolves (`go run ...@v0.35.0 upgrade --help`). create-bluprint-app 0.16.0 delegates its API step to it.

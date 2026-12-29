# Culprit roadmap

## Current focus

Tyler owns the CLI learning exercise. Start with [main.go](cmd/kubectl-culprit/main.go)
and follow the saved storage case from input to output.

- [ ] Trace the live and saved snapshot paths and explain where they meet.
- [ ] Add `--verbose` for both paths. Keep progress on stderr and preserve default output.
- [ ] Test that verbose mode leaves JSON and HTML on stdout unchanged.
- [ ] Ask Codex to review the diff and test coverage.

## Local development support

Codex owns the supporting files and reviews.

- [x] Ignore local binaries, coverage output and Task's cache.
- [x] Add [local development tasks](Taskfile.yml).
- [x] Define a [Kind lab](kind.yaml) with one control plane and two workers.
- [x] Track ownership and progress in this roadmap.
- [ ] Verify the Task commands with Task installed and smoke-test the lab on Docker.

With Go, Node.js, npm and Go Task v3 installed, run `npm --prefix web ci` once
from the repo root. Use `task demo` for offline diagnosis. For development,
run `task backend` and `task frontend` in separate terminals. Use `task test`
for checks. `task build` regenerates tracked UI assets and writes binaries to
`bin/`. Review generated changes before committing.

## Later

Tyler owns CI/CD and will decide when to begin. Other learning options include
filtering root causes, timing collection and adding one diagnosis rule with
regression tests. Pick one after the CLI exercise.

## Review workflow

Use one branch per task. Review the diff and verify the change before merging
routine local changes into main. Open a pull request for important changes,
including diagnostic behavior, permissions, or infrastructure that creates
cloud resources.

# CLAUDE.md

**Brennan Toolkit** (D21; command `brennan`) is one cross-platform app (GUI + CLI)
that prepares music for **Brennan** players (the JB7 now; B2, B3 and BB1 in Phase 8). It replaces the owner's
`jb7-hardfi-encode`, `vinylstudio-to-jb7` and `itunes-to-jb7`. The stack is **Go + Fyne**
(D2), with our own bundled audio-only LGPL ffmpeg/ffprobe (D4).

## Read first

1. [`plan.md`](plan.md): requirements by ID (§2), architecture, phases, the
   **design-decision log (§12)** and **Status (§13)**. Read Status and the latest
   decisions before changing anything.
2. Before touching an area, read its user doc in `docs/` and the developer docs in
   `docs/dev/` (once they exist; index in `docs/README.md`).
3. The old tools, for parity checks: `gh repo clone moon127/<name>` into the
   scratchpad. Their tests are the source of edge cases to port.

## Rules that must hold

- **Commits:** author and committer are the owner (repo-local `git config user.name`
  and `user.email` are already set). Commit on `main` when a piece of work is done and
  green, **and push it** (owner, 2026-12-22, D22): CI runs and, once the edge
  workflow exists, every green push becomes an edge build. Then check the CI run and
  fix anything red straight away. Messages end with the `Co-Authored-By` line only:
  no `Claude-Session:` trailer and no claude.ai session URL (`make hooks` installs a commit-msg
  hook that enforces this). Use plain, descriptive subjects written for
  a reader, because they become the release notes.
- **Tests in the same commit** as every change. Total coverage **≥90%**, enforced in
  CI. Adding a coverage exclusion needs a `D` row.
- **`make lint test` before every commit** (gofmt, go vet, golangci-lint, tests,
  coverage gate).
- **Two-agent code review before every commit of code** (`docs/dev/REVIEW.md`). Run
  both reviewers in parallel and check every finding yourself. Fix confirmed findings
  with a test. Say in the commit message what the review changed. Docs-only and
  version-bump commits are exempt.
- **Design log:** add or amend a `D<n>` row in `plan.md` §12 for any design decision,
  and update §13 Status, in the same commit.
- **User docs for every feature:** anything a user can see or do is written up in
  `docs/` before the step counts as done. That includes a generated screenshot where
  there's UI, a README feature line where relevant, and new terms in
  `docs/GLOSSARY.md`.
- **How user docs are written:** for someone who just bought a JB7, not for us:
  - task-first headings ("Add an album to your JB7"), second person, and a short
    intro saying what the page covers;
  - "Before you start" lists what's needed; then say what success looks like and
    what the usual failures are;
  - give a default for the unsure ("Not sure? Choose MP3 320k"), and put the deep
    parts under an **Advanced** heading;
  - no decision or requirement IDs, phase names or release tags in user docs. Design
    history belongs in `plan.md` and `docs/dev/`;
  - nothing about the owner's machines or "the session";
  - the README sells and points onward, with no status lists;
  - every page ends with a footer linking back to the docs index.
- **Docs review:** a docs change gets two review agents in parallel. One is a
  **technical user** who knows audio formats and the command line but not the JB7.
  The other is a **newcomer** who has just bought a JB7. Put their findings to the
  owner as a proposal and wait for a +1 before applying them.
- **Outward-facing actions** beyond pushing `main` need the owner's say-so: repo
  settings (rulesets, Pages, secrets), tags, releases, publishing docs.
- **Stable releases are the owner's call** (D22), agreed each time, as in
  microcloud-ui. Pushing to `main` and edge builds don't need asking.
- **JB7 domain rules must not regress** (see plan §2.0.1, the real stick): albums go
  in `hardfi/music/Artist   Album/`, with three spaces. **Every write to a JB7 drive
  is one file at a time, in track order, into a fresh album dir** (the JB7 plays in
  directory-entry order). Never bulk-copy to the device. An album that changes is
  rewritten whole. `id` files end every line with `CR CR LF`, matching the JB7.
  **Never create the `hardfi` or `music` dirs**: only the JB7 may make them (D15).
  The JB7 finds names only through FAT long-filename (LFN) entries, and an OS writes
  no LFN for short lowercase names (plan §2.0). Write only into an existing,
  JB7-made `hardfi/music`. No `._*` files inside album dirs (SY-17).
  **Only WAV and MP3 go onto a JB7**; convert everything else on the way (SY-12).
  No `_` in names written to the device (LY-2). Keep device rules in the device
  profile (D16). Engine code stays device-neutral, so the B2/B3/BB1 profiles
  (Phase 8, D17) can be added without rework.
- **Never delete user music without an explicit option** (`--delete-originals` or its
  GUI checkbox), and only after the converted file is verified.
- **Test fixtures:** generate audio (ffmpeg `lavfi` tones) or use tiny committed files.
  Never commit the owner's music, real library paths or personal metadata.

## Environment (owner's machines)

- The owner develops on **macOS and Linux**, and doesn't test on Windows. Windows
  confidence comes from CI and a beta tester.
- Go 1.27 and golangci-lint 2.x come from Homebrew. The local folder is
  `~/code/brennan-tools`, and its remote is `github.com/moon127/brennan-toolkit` (public; renamed from `jb7-toolkit`).
- `gh` is installed and logged in as `moon127`, with the `repo` and `workflow` scopes.
  Use it for Actions runs and logs.
- The shell is zsh: an unquoted `$VAR` holding several words is **not** split.

## Gotchas learned the hard way

(Add entries as they're found.)

- **macOS's `/bin/bash` is 3.2**, and GitHub's Mac machines run our
  `#!/usr/bin/env bash` scripts with it (Homebrew's bash comes first on the
  owner's PATH). Under 3.2, in a script with an EXIT trap, **any expansion
  error** exits **0**: `${VAR:?}`, an unbound variable or `$1` under `set -u`, an
  empty `"${arr[@]}"` under `set -u`, `${arr[-1]}`, `${x,,}`, or a non-number in
  `[[ $x -gt 0 ]]`. `$?` is 0 inside the trap, so it can't keep the status.
  Ordinary command failures keep theirs. Check arguments with
  `[[ ... ]] || { echo ... >&2; exit 1; }` before the trap, and for a long script
  use a sentinel: `trap '...; [[ -n ${finished:-} ]] || exit 1' EXIT` with
  `finished=1` at the end (as `scripts/test-scripts.sh` does). On a Mac, `make test` runs the script tests with 3.2 (a `bash` link to
  `/bin/bash` first on PATH), so these show up locally.
- **A green edge build means `build-macos` succeeded too**, not cancelled:
  GitHub often cancels it for lack of Mac machines, and the run's other builds
  still publish. Check `gh run view <id> --json jobs` (and re-run it) before
  tagging. 0.1.0's first tag skipped this, and only the release's macOS tests
  caught a bug.

## Owner preferences

- Plain, concise reports: what changed, what was verified (and how), what's left.
  Say plainly when something wasn't tested.
- Ask before anything outward-facing or outside the agreed scope. Within the agreed
  scope, just proceed.
- High standards for tests (≥90%) and docs (beginner-friendly and complete for
  technical users), as in the owner's `microcloud-ui`.

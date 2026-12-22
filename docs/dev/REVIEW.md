# Code and docs review

Every change is reviewed by two independent review agents before it's committed.
The two read the same change from different starting points, so between them
they cover more than one would. The session that wrote the change checks every
finding itself and fixes or records each one. A finding is never accepted or
dismissed on an agent's word alone.

## Code review

### How to run it

1. Finish the change, with tests, and get `make check` green.
2. Start both reviewers **in parallel**, each with the brief below plus:
   - the change: the diff (`git diff`, or `git diff <from>..HEAD`), the commit
     subjects, and the `plan.md` requirement IDs and decisions it touches;
   - "review the change, but follow it into the code it calls and the code that
     calls it".
3. Check each finding yourself: read the code, and reproduce the problem in a
   test. Mark each one: confirmed, not a problem (say why), or needs the owner.
4. Fix what's confirmed, with a test that reproduces the problem, then run
   `make check` again.
5. Record it. The commit message says the change was reviewed and what the review
   changed. Anything left open goes in `plan.md` Status.

Small changes (typos, docs only, version bumps) don't need a code review. Anything
touching file writes, deletes, the device, ffmpeg, the network, CI or releases
always does.

### The briefs

Both reviewers are **read-only**: no edits, no commits, no network, and no writes
to any drive. They may read files, run read-only shell commands and run existing
tests (`go test ./internal/<pkg>/...`). They first read `CLAUDE.md`, `plan.md`
(the requirements, decisions and Status) and the docs for the areas the change
touches.

**Reviewer A: data safety and correctness.** Can a user lose music? Look at
deletes (originals, album rewrites, cleanup), overwrites and conflict handling,
and path handling (names from tags reaching the filesystem: `..`, separators,
FAT32-illegal characters, length). Check the JB7 rules: no `hardfi`/`music`
creation, ordered copy, no stray `._*` entries. Check cancellation (partial files
left behind, half-written albums), error handling, races, and that the ffmpeg
command lines do what the requirement says.

**Reviewer B: what reaches users and machines.** Cross-platform behaviour (Windows
paths and drive letters, case-insensitive filesystems, macOS and Linux
differences). Running subprocesses (argument injection, what's on `PATH`). The GUI
and CLI: what's shown, error messages, accessibility, and whether a beginner can
recover. The network (MusicBrainz etiquette, timeouts). CI and supply chain:
action pinning, workflow permissions, dependencies, the bundled ffmpeg build and
its licence. Docs: do they match the behaviour?

### What each returns

A numbered list of findings, most severe first. For each: a title; severity
(Critical, High, Medium, Low, Info); confidence (confirmed by reading code,
likely, or speculative); `file:line`; what's wrong, with a concrete scenario; and
a proposed fix plus a test that would catch it. Then "Checked and found OK": what
was reviewed without a finding. No generic advice: every finding points at real
code.

## Docs review

A change to the user docs gets two review agents in parallel:

- **A technical user** who knows audio formats and the command line, but not the
  JB7. Is it accurate, complete and precise? Does the reference match the code?
- **A newcomer** who has just bought a JB7 and found this project. Can they follow
  it? Where do they get stuck, and what words don't they know?

Their findings go to the owner as a proposal. Nothing is applied until the owner
gives a +1.

---

[Back to the docs index](../README.md)

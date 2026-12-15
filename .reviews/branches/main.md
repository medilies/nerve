# Review record: main

Target: main. Last reviewed commit: c7ecf14, with uncommitted changes (the git retry, `fix:`).

## Rounds

- 2026-12-15, fast, full diff (uncommitted on c7ecf14), ship after fixes.
- 2026-12-15, fast, round 1's fixes and the first-answer retry, ship after fixes.
- 2026-12-15, fast, round 2's fixes, ship after fixes; the loop stopped at its third round, so R3.1's fix is not reviewed.

## Settled decisions

- git cannot bound an HTTPS connect, so nerve bounds and retries attempts of `fetch`, `push` and `ls-remote`; other git commands keep one attempt.
- Up to 3 attempts within the caller's budget. An attempt is stopped and tried again only when the remote has not answered within 15 s, seen through git's packet trace on fd 3; once it answers, the attempt may take what is left (decided on R1.2).
- GLOSSARY.md is ahead of the code on the terms of docs/plans/user-settings.md.

## Findings

- R1.1 docs/not-bugs.md:61, Docs: "A fetch checks out the whole repo, under git's two-minute bound" is wrong now; a source fetch gets 15 s, 15 s, then 90 s, each attempt starting over. fixed, uncommitted
- R1.2 internal/brain/infra/files.go gitWithin, Correctness (settled decision to confirm): an attempt is killed at 15 s even while data flows. A Brain fetch at sync needing 16-30 s used to pass in its 30 s and now always fails (15 s, then 15 s); a source fetch needing over 90 s fails each time. settled: retry only while the remote has not answered; fixed, uncommitted

- R2.1 internal/brain/infra/files.go gitOnce env, Correctness: the user's GIT_TRACE=3 or GIT_TRACE2_EVENT=3 writes to the fd read as the remote's answer, so a stalled connect is never retried. fixed, uncommitted (GIT_TRACE* dropped from git's environment)
- R2.2 internal/brain/infra/files.go gitOnce comment, Docs: over git://, git traces its own request first, so it is never retried. fixed, uncommitted (comment says so)
- R2.3 internal/brain/infra/files_test.go TestGitSaysHowOftenARemoteDidNotAnswer, Tests: a 1 s budget with 200 ms attempts could give 2 attempts on a slow host. fixed, uncommitted (3 s budget)
- R3.1 internal/brain/infra/files.go gitOnce env, Correctness: trace2.eventTarget, normalTarget or perfTarget = 3 in the user's git config writes to the fd read as the remote's answer, as R2.1 did. fixed, uncommitted (GIT_TRACE2, GIT_TRACE2_EVENT, GIT_TRACE2_PERF set to 0)
- R2.4 internal/brain/infra/files.go gitOnce, Readability: `answered` means something only with errNoAnswer; it could live in the error. open

## Checked, no issue

- R1: `subcommand` finds the command past `-c` options, as sources.go passes them.
- R1: budget arithmetic: 1 attempt when the budget is at most 15 s, 2 for 30 s, 3 for 2 min; the loop always ends.
- R1: only a timeout is retried; an exit error or other failure returns at once.
- R1: a fetch killed mid-pack leaves no lock file, and the next fetch passes.
- R1: the tests restore `attemptTimeout` and GIT_CONFIG_*; none runs in parallel; no network.
- R1: no doc other than not-bugs.md names the old bound or message.
- R2: the trace pipe never blocks git; its write end closes after Start, its read end on return; the process-group kill covers remote-https and ssh.
- R2: HTTPS to a dead address and ssh with a sleeping command trace nothing before an answer.
- R2: the slow-pack test fails when the timer cancels whatever was heard.
- R3: no git trace variable lacks the GIT_TRACE prefix; nothing in nerve relies on the user's GIT_TRACE variables.
- R3: the GIT_TRACE2* variables set to 0 override a git config's trace2 targets; empty values do not, and `-c trace2.*=` is ignored.

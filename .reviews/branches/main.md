# Review record: main

Target: main. Last reviewed commit: c731bc9, with uncommitted changes (rounds 4 and 5's fixes).

## Rounds

- 2026-12-15, fast, full diff (uncommitted on c7ecf14), ship after fixes.
- 2026-12-15, fast, round 1's fixes and the first-answer retry, ship after fixes.
- 2026-12-15, fast, round 2's fixes, ship after fixes; the loop stopped at its third round, so R3.1's fix is not reviewed.
- 2026-12-15, deep, delta 10b0ecd..c731bc9 (a sync overwrites drift; drop the local overlay), ship after fixes (docs); the loop stopped at round 1: no reproduced bug, decisions open.
- 2026-12-15, normal (deep on a delta under 300 lines), round 4's uncommitted fixes, ship after fixes; no bug, test and doc findings fixed.
- 2026-12-15, fast, round 5's fixes, ship; no bug, nits fixed, R5.12 open.

## Settled decisions

- git cannot bound an HTTPS connect, so nerve bounds and retries attempts of `fetch`, `push` and `ls-remote`; other git commands keep one attempt.
- Up to 3 attempts within the caller's budget. An attempt is stopped and tried again only when the remote has not answered within 15 s, seen through git's packet trace on fd 3; once it answers, the attempt may take what is left (decided on R1.2).
- GLOSSARY.md is ahead of the code on the terms of docs/plans/user-settings.md.
- A sync overwrites drift; there is no record of what a file held before nerve, so `project rm` takes out a value the checkout had before when the Brain set it the same (ADR 0018).
- No local overlay; old `overlays/` files are left untouched, with no migration code (ADR 0017).
- First contact overwrites, reporting the old value beside the new.
- A value the Brain sets is nerve's from then on, even where the checkout held it first and nothing was written (R4.2).
- Drift is a value the Brain sets that its file holds otherwise than both the Brain and what nerve last wrote, a value there before nerve wrote it included (R4.1, R5.1).
- R4.15-R4.18 are done as the first step of change 4.

## Findings

- R1.1 docs/not-bugs.md:61, Docs: "A fetch checks out the whole repo, under git's two-minute bound" is wrong now; a source fetch gets 15 s, 15 s, then 90 s, each attempt starting over. fixed in 10b0ecd
- R1.2 internal/brain/infra/files.go gitWithin, Correctness (settled decision to confirm): an attempt is killed at 15 s even while data flows. A Brain fetch at sync needing 16-30 s used to pass in its 30 s and now always fails (15 s, then 15 s); a source fetch needing over 90 s fails each time. settled: retry only while the remote has not answered; fixed in 10b0ecd

- R2.1 internal/brain/infra/files.go gitOnce env, Correctness: the user's GIT_TRACE=3 or GIT_TRACE2_EVENT=3 writes to the fd read as the remote's answer, so a stalled connect is never retried. fixed in 10b0ecd (GIT_TRACE* dropped from git's environment)
- R2.2 internal/brain/infra/files.go gitOnce comment, Docs: over git://, git traces its own request first, so it is never retried. fixed in 10b0ecd (comment says so)
- R2.3 internal/brain/infra/files_test.go TestGitSaysHowOftenARemoteDidNotAnswer, Tests: a 1 s budget with 200 ms attempts could give 2 attempts on a slow host. fixed in 10b0ecd (3 s budget)
- R3.1 internal/brain/infra/files.go gitOnce env, Correctness: trace2.eventTarget, normalTarget or perfTarget = 3 in the user's git config writes to the fd read as the remote's answer, as R2.1 did. fixed in 10b0ecd (GIT_TRACE2, GIT_TRACE2_EVENT, GIT_TRACE2_PERF set to 0)
- R2.4 internal/brain/infra/files.go gitOnce, Readability: `answered` means something only with errNoAnswer; it could live in the error. open

- R4.1 internal/brain/domain/settings.go:438 and docs/sync.md:140, Docs: drift is "changed since nerve last wrote it", yet `nerve status` on a checkout with no state reports a scalar that differs from the Brain as drift (list items are not). fixed, uncommitted (drift reworded in GLOSSARY, sync.md and Reconcile: held otherwise by other than nerve, before its first write included)
- R4.2 internal/brain/domain/settings.go Reconcile and reconcileList, Correctness (settled decision to confirm): a personal value the Brain later sets the same becomes nerve's with nothing written ("up to date"); when the Brain drops it, the next sync unsets it. The settled text says "once written". settled: a value the Brain sets is nerve's from then on, even with nothing written; sync.md says so
- R4.3 cmd/nerve/skill/SKILL.md:18 against :45, Docs: line 18 sends a secret to `settings.local.json` by hand; line 45 says never edit what nerve writes, `settings.local.json` included. fixed, uncommitted
- R4.4 cmd/nerve/skill/SKILL.md:93, Docs: "needs `nerve allow add` before `--common` takes it"; a project's `setting set` refuses such a key too now. fixed, uncommitted
- R4.5 docs/sync.md:66-67, Docs: "since you may keep secrets in it" gives a reason in a user doc. fixed, uncommitted
- R4.6 docs/not-bugs.md, Docs: the moved-checkout item went, but `project rm` taking out a value the checkout had before nerve (when the Brain sets it the same) is now general and listed nowhere as kept on purpose. fixed, uncommitted
- R4.7 CLAUDE.md Design "It removes only what it made", Docs: contradicts ADR 0018, under which a value the Brain sets is nerve's. fixed, uncommitted (CLAUDE.md: "or what the Brain sets", ADR 0018)
- R4.8 docs/brain.md, Docs: no user doc says old `overlays/` files are no longer read and stay on disk. dropped: no migration help, by decision
- R4.9 README.md "The Brain wins" bullet, Docs: restates sync.md's drift rule (one fact, one doc). fixed, uncommitted
- R4.10 internal/brain/domain/settings_test.go:218, Tests: the property test builds its expected result from `rc.Personal`, so dropping personal settings passes it (other tests catch it). fixed, uncommitted
- R4.11 internal/brain/app/sync.go:309, Tests: counting EvPersonal as a change survives the suite; no test checks a sync finding only personal settings says "up to date". fixed, uncommitted
- R4.12 internal/brain/app, Tests: no app or script test of first contact, or of a moved checkout, whose file differs from the Brain; only domain covers it. fixed, uncommitted
- R4.13 internal/brain/infra/files.go:156, Tests: no test reads a state holding an old `"before"` key; making decodeJSON strict survives the suite. fixed, uncommitted
- R4.14 cmd/nerve/testdata/script/drift.txtar, Tests: no script runs `nerve status --hook` with drift; the hook's two fixes are unchecked. fixed, uncommitted
- R4.15 internal/brain/app/sync.go driftSite, Design: only status uses it; move it to status.go. open: first step of change 4, by decision
- R4.16 internal/brain/domain/settings.go Change, Design: drift reuses Change with Before and After swapped, and an item drift's After is always "unset"; a Drift type would say what it is. open: first step of change 4, by decision
- R4.17 internal/brain/app status.go and sync.go, Design: both read, build Want and Reconcile a file; a shared helper and a file state of settings and personal would serve the user's file in change 4. open: first step of change 4, by decision
- R4.18 internal/brain/app/settings.go, Design: changeSetting/changeOneSetting and RemoveSetting/removeSetting are one-caller splits. open: first step of change 4, by decision
- R4.19 internal/brain/app/settings.go changeOneSetting, Design: a refused setting returns after `fresh` without syncing here. settled: a refused command changes nothing, so nothing to sync; in not-bugs.md
- R4.20 internal/brain/app/sync_test.go:97, Tests: no closing `synced` line asserted. dropped: TestASyncReplacesAStateItCannotRead guards it
- R4.21 internal/brain/domain/settings.go Reconciliation, Design: Next and Write suspected redundant. dropped: Write also covers a gone file, Next feeds the state
- R5.1 docs/sync.md:141, GLOSSARY.md:128, internal/brain/domain/settings.go:438, Docs: drift was worded as "before nerve first synced", but a value there before the Brain sets a key is drift at any later sync too; the three places worded it three ways. fixed, uncommitted (one wording: otherwise than both the Brain and what nerve last wrote)
- R5.2 cmd/nerve/main.go:30, cmd/nerve/skill/SKILL.md:73, Docs: drift still "changed here". fixed, uncommitted
- R5.3 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: the R4.10 check read top-level keys only (nested personal items unchecked), skipped keys changed since nerve wrote them, and would panic on a list of objects. fixed, uncommitted (per leaf, items by deep equality, a list of objects and a nested sibling key in the generators; three mutations caught)
- R5.4 internal/brain/app/sync_test.go TestASyncOfAMovedCheckoutOverwritesWhatItHoldsOtherwise, Tests: carried no links, so it took the first-contact path, and aliased /w/old's settings. fixed, uncommitted (links moved, settings copied; the moved path is taken)
- R5.5 internal/brain/domain/settings_test.go, Hygiene: one-caller `asList` and `holdsNoSetting` restating `emptyLeaf`'s rule; the block inline in checkReconcile. fixed, uncommitted (a named helper; both gone)
- R5.6 internal/brain/app/project_test.go:279, Docs: failure message said "since nerve wrote it" where nothing was written. fixed, uncommitted
- R5.7 internal/brain/infra/machine_files_test.go TestAStateFromAnOlderNerveIsReadWithoutTheKeysItNoLongerHas, Tests: asserts State and States. dropped: one behaviour, an old state reads, through both readers
- R5.8 .reviews/branches/main.md:3, Record: header said no uncommitted changes. fixed, uncommitted
- R5.9 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: skipped every leaf on the path of one of last's, though Reconcile keeps such a value; a drop there passed. fixed, uncommitted (skips only a setting Reconcile takes as a whole: last held another shape on its path and want sets it)
- R5.10 cmd/nerve/main.go:30, Docs: "values held here otherwise" had no referent. fixed, uncommitted
- R5.11 internal/brain/app/sync_test.go moved-checkout test, Readability: loop variable shadowed the project. fixed, uncommitted
- R5.12 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: an empty list in the file is never asserted, nor `[]` generated. open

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
- R4: Reconcile, reconcileList and Strip held over 60,000 random triples without duplicate items: a second run is stable, every want value lands, a file's own key survives, a key at `last` is not drift.
- R4: sync never prints drift; it reports each overwrite once as `set … (was …)`.
- R4: no code, doc, skill or script still names the overlay, `kept`, `Before` or a removed symbol, outside records and GLOSSARY's Avoid notes.
- R4: `sync -f` mentions all concern the Brain's unpushed work.
- R4: old state files are read leniently, so a `"before"` key does not fail the read.
- R4: a refused `setting set` pushes, saves and reports nothing.
- R4: `status` counts drift once among the changes that wait and shows its line.
- R4: a new `settings.local.json` stays readable by the user only.
- R4: ADR status lines on 0003, 0005, 0009, 0010 and 0016; CI depends on no removed file.
- R5: each round-4 test fails under the mutation it targets (EvPersonal counted, strict decodeJSON, drift or its fix gone from the hook, drift kept).
- R5: the README anchor and the ADR 0018 links resolve; the not-bugs lines on project rm and a refused setting set hold in the code.
- R5: the drift.txtar hook regex checks both fixes and its escaping matches the JSON.

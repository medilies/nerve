# Review record: main

Target: main. Last reviewed commit: 5ace2b2, with uncommitted changes (round 8's fixes).

## Rounds

- 2026-12-15, fast, full diff (uncommitted on c7ecf14), ship after fixes.
- 2026-12-15, fast, round 1's fixes and the first-answer retry, ship after fixes.
- 2026-12-15, fast, round 2's fixes, ship after fixes; the loop stopped at its third round, so R3.1's fix is not reviewed.
- 2026-12-15, deep, delta 10b0ecd..c731bc9 (a sync overwrites drift; drop the local overlay), ship after fixes (docs); the loop stopped at round 1: no reproduced bug, decisions open.
- 2026-12-15, normal (deep on a delta under 300 lines), round 4's uncommitted fixes, ship after fixes; no bug, test and doc findings fixed.
- 2026-12-15, fast, round 5's fixes, ship; no bug, nits fixed, R5.12 open.
- 2026-12-15, deep, delta 8a06b79..working tree (change 4: user settings replace common), ship after fixes (docs, decisions); R7.1 and R7.2 fixed.
- 2026-12-15, fast, round 7's fixes, ship; no bug, a test tightened. Then every open R7 finding fixed by decision.
- 2026-12-16, normal, 8a06b79..5ace2b2 (change 4 after its round 7 refactor), ship after fixes; R8.1-R8.6 fixed, docs and design open.
- 2026-12-16, fast, round 8's fixes, ship; no bug. A setting command whose Brain holds a refused value elsewhere pushes, then stops on it, for both places, as before.
- 2026-12-16, round 8's open findings fixed by decision; R8.10 left to the release notes.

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
- User settings go to `~/.claude/settings.json` only, whatever CLAUDE_CONFIG_DIR says; project settings to `.claude/settings.local.json`; never merged (ADR 0019).
- `common` is refused as an unknown key, with no migration code; `--user` replaces `--common`; `setting rm --all` is gone (ADR 0019).
- A full sync writes the user file; `sync --here` leaves it. A linked or invalid user file is a problem of that file alone (ADR 0019).
- One allow-list for project and user settings; a user-level deny is the user's judgment (ADR 0019).
- A first `--user` write over a value the user set by hand replaces it, reporting the old value (ADR 0018, R4.2); confirmed by B in round 7.
- EvDropped keeps Project "" for the user settings; only syncing the user's file got its own kinds (R7.21, R8.13).
- A user-level plugin or hook key is refused: nerve writes them only in projects (R7.3). The refusal of `common` names `user` (R7.13); that is no migration code.

## Findings

- R1.1 docs/not-bugs.md:61, Docs: "A fetch checks out the whole repo, under git's two-minute bound" is wrong now; a source fetch gets 15 s, 15 s, then 90 s, each attempt starting over. fixed in 10b0ecd
- R1.2 internal/brain/infra/files.go gitWithin, Correctness (settled decision to confirm): an attempt is killed at 15 s even while data flows. A Brain fetch at sync needing 16-30 s used to pass in its 30 s and now always fails (15 s, then 15 s); a source fetch needing over 90 s fails each time. settled: retry only while the remote has not answered; fixed in 10b0ecd

- R2.1 internal/brain/infra/files.go gitOnce env, Correctness: the user's GIT_TRACE=3 or GIT_TRACE2_EVENT=3 writes to the fd read as the remote's answer, so a stalled connect is never retried. fixed in 10b0ecd (GIT_TRACE* dropped from git's environment)
- R2.2 internal/brain/infra/files.go gitOnce comment, Docs: over git://, git traces its own request first, so it is never retried. fixed in 10b0ecd (comment says so)
- R2.3 internal/brain/infra/files_test.go TestGitSaysHowOftenARemoteDidNotAnswer, Tests: a 1 s budget with 200 ms attempts could give 2 attempts on a slow host. fixed in 10b0ecd (3 s budget)
- R3.1 internal/brain/infra/files.go gitOnce env, Correctness: trace2.eventTarget, normalTarget or perfTarget = 3 in the user's git config writes to the fd read as the remote's answer, as R2.1 did. fixed in 10b0ecd (GIT_TRACE2, GIT_TRACE2_EVENT, GIT_TRACE2_PERF set to 0)
- R2.4 internal/brain/infra/files.go gitOnce, Readability: `answered` means something only with errNoAnswer; it could live in the error. open

- R4.1 internal/brain/domain/settings.go:438 and docs/sync.md:140, Docs: drift is "changed since nerve last wrote it", yet `nerve status` on a checkout with no state reports a scalar that differs from the Brain as drift (list items are not). fixed in 8a06b79 (drift reworded in GLOSSARY, sync.md and Reconcile: held otherwise by other than nerve, before its first write included)
- R4.2 internal/brain/domain/settings.go Reconcile and reconcileList, Correctness (settled decision to confirm): a personal value the Brain later sets the same becomes nerve's with nothing written ("up to date"); when the Brain drops it, the next sync unsets it. The settled text says "once written". settled: a value the Brain sets is nerve's from then on, even with nothing written; sync.md says so
- R4.3 cmd/nerve/skill/SKILL.md:18 against :45, Docs: line 18 sends a secret to `settings.local.json` by hand; line 45 says never edit what nerve writes, `settings.local.json` included. fixed in 8a06b79
- R4.4 cmd/nerve/skill/SKILL.md:93, Docs: "needs `nerve allow add` before `--common` takes it"; a project's `setting set` refuses such a key too now. fixed in 8a06b79
- R4.5 docs/sync.md:66-67, Docs: "since you may keep secrets in it" gives a reason in a user doc. fixed in 8a06b79
- R4.6 docs/not-bugs.md, Docs: the moved-checkout item went, but `project rm` taking out a value the checkout had before nerve (when the Brain sets it the same) is now general and listed nowhere as kept on purpose. fixed in 8a06b79
- R4.7 CLAUDE.md Design "It removes only what it made", Docs: contradicts ADR 0018, under which a value the Brain sets is nerve's. fixed in 8a06b79 (CLAUDE.md: "or what the Brain sets", ADR 0018)
- R4.8 docs/brain.md, Docs: no user doc says old `overlays/` files are no longer read and stay on disk. dropped: no migration help, by decision
- R4.9 README.md "The Brain wins" bullet, Docs: restates sync.md's drift rule (one fact, one doc). fixed in 8a06b79
- R4.10 internal/brain/domain/settings_test.go:218, Tests: the property test builds its expected result from `rc.Personal`, so dropping personal settings passes it (other tests catch it). fixed in 8a06b79
- R4.11 internal/brain/app/sync.go:309, Tests: counting EvPersonal as a change survives the suite; no test checks a sync finding only personal settings says "up to date". fixed in 8a06b79
- R4.12 internal/brain/app, Tests: no app or script test of first contact, or of a moved checkout, whose file differs from the Brain; only domain covers it. fixed in 8a06b79
- R4.13 internal/brain/infra/files.go:156, Tests: no test reads a state holding an old `"before"` key; making decodeJSON strict survives the suite. fixed in 8a06b79
- R4.14 cmd/nerve/testdata/script/drift.txtar, Tests: no script runs `nerve status --hook` with drift; the hook's two fixes are unchecked. fixed in 8a06b79
- R4.15 internal/brain/app/sync.go driftSite, Design: only status uses it; move it to status.go. fixed in 5ace2b2
- R4.16 internal/brain/domain/settings.go Change, Design: drift reuses Change with Before and After swapped, and an item drift's After is always "unset"; a Drift type would say what it is. fixed in 5ace2b2
- R4.17 internal/brain/app status.go and sync.go, Design: both read, build Want and Reconcile a file; a shared helper and a file state of settings and personal would serve the user's file in change 4. fixed in 5ace2b2
- R4.18 internal/brain/app/settings.go, Design: changeSetting/changeOneSetting and RemoveSetting/removeSetting are one-caller splits. fixed in 5ace2b2
- R4.19 internal/brain/app/settings.go changeOneSetting, Design: a refused setting returns after `fresh` without syncing here. settled: a refused command changes nothing, so nothing to sync; in not-bugs.md
- R4.20 internal/brain/app/sync_test.go:97, Tests: no closing `synced` line asserted. dropped: TestASyncReplacesAStateItCannotRead guards it
- R4.21 internal/brain/domain/settings.go Reconciliation, Design: Next and Write suspected redundant. dropped: Write also covers a gone file, Next feeds the state
- R5.1 docs/sync.md:141, GLOSSARY.md:128, internal/brain/domain/settings.go:438, Docs: drift was worded as "before nerve first synced", but a value there before the Brain sets a key is drift at any later sync too; the three places worded it three ways. fixed in 8a06b79 (one wording: otherwise than both the Brain and what nerve last wrote)
- R5.2 cmd/nerve/main.go:30, cmd/nerve/skill/SKILL.md:73, Docs: drift still "changed here". fixed in 8a06b79
- R5.3 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: the R4.10 check read top-level keys only (nested personal items unchecked), skipped keys changed since nerve wrote them, and would panic on a list of objects. fixed in 8a06b79 (per leaf, items by deep equality, a list of objects and a nested sibling key in the generators; three mutations caught)
- R5.4 internal/brain/app/sync_test.go TestASyncOfAMovedCheckoutOverwritesWhatItHoldsOtherwise, Tests: carried no links, so it took the first-contact path, and aliased /w/old's settings. fixed in 8a06b79 (links moved, settings copied; the moved path is taken)
- R5.5 internal/brain/domain/settings_test.go, Hygiene: one-caller `asList` and `holdsNoSetting` restating `emptyLeaf`'s rule; the block inline in checkReconcile. fixed in 8a06b79 (a named helper; both gone)
- R5.6 internal/brain/app/project_test.go:279, Docs: failure message said "since nerve wrote it" where nothing was written. fixed in 8a06b79
- R5.7 internal/brain/infra/machine_files_test.go TestAStateFromAnOlderNerveIsReadWithoutTheKeysItNoLongerHas, Tests: asserts State and States. dropped: one behaviour, an old state reads, through both readers
- R5.8 .reviews/branches/main.md:3, Record: header said no uncommitted changes. fixed in 8a06b79
- R5.9 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: skipped every leaf on the path of one of last's, though Reconcile keeps such a value; a drop there passed. fixed in 8a06b79 (skips only a setting Reconcile takes as a whole: last held another shape on its path and want sets it)
- R5.10 cmd/nerve/main.go:30, Docs: "values held here otherwise" had no referent. fixed in 8a06b79
- R5.11 internal/brain/app/sync_test.go moved-checkout test, Readability: loop variable shadowed the project. fixed in 8a06b79
- R5.12 internal/brain/domain/settings_test.go keepsTheFilesOwn, Tests: an empty list in the file is never asserted, nor `[]` generated. open
- R7.1 internal/brain/app/sync.go syncUser, Correctness: an unreadable user state was reported on every full sync and status, and never replaced, while the Brain held no user settings (early return before SaveUserState). fixed in 5ace2b2
- R7.2 internal/brain/app/settings.go changeSetting, Correctness: `setting set --user` of a key no list allows said to write it in `.claude/settings.local.json`; it now names the user's file. SKILL.md line updated. fixed in 5ace2b2
- R7.3 internal/brain/domain/manifest.go Refusals and app/settings.go changeSetting, Correctness (message): for a `user.settings.` hooks or enabledPlugins key, "share a plugin with nerve plugin add, a hook in hooks" names commands that reach only projects. fixed in 5ace2b2 (user: "nerve writes it only in a project, from the plugins and hooks it lists", with rm --user in check and the user's file in setting set)
- R7.4 internal/brain/app/sync.go Sync and status.go userStatus, Readability: a problem with the user file names its path twice (`problem P: P: must hold a JSON object`), the link refusal too. fixed in 5ace2b2 (a problem whose error names the file has no Path)
- R7.5 internal/brain/app/user_settings_test.go, Tests: no test fails without userStatus's unreadable-state events, its unreadable-file problem, syncUser's SaveUserState error, or status's guard after the Brain drops every user setting while a state exists (mutations pass). fixed in 5ace2b2 (tests of each, plus no home folder and a linked ~/.claude)
- R7.6 internal/brain/infra/user_file_test.go, Tests: removing plain()'s HOME guard passes every test (nerve would write a relative `~/.claude/settings.json`); nothing pins an existing file's mode through UserFile; TestUserFileRefusesAFileThatIsNotAJSONObject writes truncated JSON. fixed in 5ace2b2 (UserFile gone; UserSettingsPath tested with CLAUDE_CONFIG_DIR and without HOME; links tested in app; modes by trees_test)
- R7.7 internal/brain/app/fakes_test.go:284 and sync.go:33-37, Hygiene: fakeTrees's comment sits above fakeMachine.UserState; a reflowed comment line runs to 100 columns. fixed in 5ace2b2
- R7.8 README.md:10-16, Docs: "into the projects that list what they need from it, and nowhere else" and "no tool a project needs is denied" no longer hold with user settings and a user-level deny. fixed in 5ace2b2
- R7.9 cmd/nerve/skill/SKILL.md:128, Docs: "Left to the user: syncClaudeAiSkills: false in their user settings.json" is now `nerve setting set --user syncClaudeAiSkills false`, and contradicts line 47. fixed in 5ace2b2 (moved to the every-project line as nerve setting set --user)
- R7.10 cmd/nerve/skill/SKILL.md:32 and :72-79, Docs: no bullet reads the `user` status line; the drift bullet names only commands that sync this checkout, while a full sync drops the user file's drift; "/nerve on its own" omits the user file. fixed in 5ace2b2
- R7.11 docs/adr/0019, Docs: its Context gives ADR 0005's reason as "a user-level value overrides a project's"; 0005 gave others (hard to see and undo, deny rules combine, piling up). The precedence claims are not checked at the source. fixed in 5ace2b2 (ADR 0005's reasons, and the precedence claims checked at code.claude.com and linked)
- R7.12 docs/adr/0011 and 0014, Docs: both name `common` or `--common`/`--all`, which ADR 0019 changes, and carry no status line; 0019's Status names only 0003 and 0005. fixed in 5ace2b2
- R7.13 `brain.json: unknown key "common"`, Docs/usability: the error does not name `user`; the rename is written only in ADR 0019. fixed in 5ace2b2 (the refusal names "user": {"settings": ...})
- R7.14 docs/sync.md:73-74 and :129-131, Docs: two unwrapped lines; "in it and in your user settings file" is ambiguous. fixed in 5ace2b2
- R7.15 docs/sync.md:184-190, Docs: "A user setting taken out leaves your user settings file at the next full sync"; `setting rm --user` writes it at once here. fixed in 5ace2b2
- R7.16 README.md:27-29, docs/brain.md:84-85, SKILL.md:43 and :95, ADR 0019, Docs: "a tool denied in your user settings is denied in every project" is stated in four docs; it belongs in brain.md. fixed in 5ace2b2 (kept in brain.md and the skill's ask-first line)
- R7.17 .reviews, Record: header still named c731bc9; K2 named `--common`. fixed in 5ace2b2
- R7.18 internal/brain/app/settings.go settingsOf, Design: returns a label that RemoveSetting parses back with CutPrefix("project "); return the project name ("" for user) and build the label once. fixed in 5ace2b2 (settingsOf returns the project name; place() builds the label)
- R7.19 internal/brain/app/settings.go settingSync, Design: returns a closure shaped by syncUser and reads the user file twice; a precheck plus one if at the end of changeSetting and RemoveSetting would do. fixed in 5ace2b2 (settingPrecheck and syncSetting)
- R7.20 internal/brain/app/settings.go and cmd/nerve/main.go, Design: `user bool` threads through six functions beside `item bool`, and onePlace takes a flag name; a `User` field on ProjectRef and a verb string would replace them. fixed in 5ace2b2 (ProjectRef.User; onePlace gone; a verb string)
- R7.21 internal/brain/app/events.go, Design: an empty Project means the user settings for EvDropped, EvSynced and EvUpToDate, while EvUser is a kind; pick one (two user kinds, or EvUser details); the Project comment is stale. fixed in 5ace2b2 (EvUserSynced and EvUserUpToDate; EvSynced and EvUpToDate are checkouts only)
- R7.22 internal/brain/infra/user_file.go and app/ports.go UserSettings, Design: Read and Write equal Trees.ReadSettings/WriteSettings, and plain() repeats the Lstat link loop of trees.go; a path-only port with the link check in app would replace them, or at least reuse isLink. fixed in 5ace2b2 (UserSettings port gone; Machine.UserSettingsPath, Trees reads and writes, link check in app userFile)
- R7.23 internal/brain/app/sync.go settingsFile, Design: a struct of two closures with two constructors; an interface or a path over Trees is smaller; reconcile is a method, writeSettings a function. fixed in 5ace2b2 (reconcile and writeSettings are App methods on a path)
- R7.24 internal/brain/app/sync.go syncUser and status.go userStatus, Design: both inline the unreadable-state rule and the `want == nil && st.Settings == nil` guard; one helper, as `a.state` for checkouts, would hold them. fixed in 5ace2b2 (userState mirrors a.state for sync; status keeps its own, as treeStatus does)
- R7.25 internal/brain/app/status.go driftSite, Design: three strings and one method, built in two near-identical literals. fixed in 5ace2b2 (driftEvent)
- R7.26 internal/brain/domain/settings.go Drift, Design: Key always equals Dotted(Leaf); File "unset" is a sentinel app reads back. fixed in 5ace2b2 (Key dropped; "unset" kept, the shown form events use)
- R7.27 internal/brain/domain/manifest.go Manifest.User, Readability: holds only the user settings; UserSettings is the GLOSSARY's word. fixed in 5ace2b2
- R7.28 internal/brain/infra/files.go readObject, Correctness: a user file holding null or blank reads as `{}` and is overwritten. dropped: on purpose and unchanged, it holds no setting
- R7.29 internal/brain/infra/machine_files.go SaveUserState, Correctness: a directory at `state/user.json` fails `setting set --user` after the push. dropped: contrived; tree states share it
- R8.1 internal/brain/app/settings.go syncSetting, Correctness: a `--user` setting command wrote refused user settings (a hand-pushed `enabledPlugins` or `hooks` key) into `~/.claude/settings.json`; the project path stops on them. fixed, uncommitted
- R8.2 internal/brain/infra/machine_files.go UserSettingsPath, Correctness: a relative `$HOME` gave a relative path, so `HOME=rel nerve sync` wrote `rel/.claude/settings.json` under the working directory. fixed, uncommitted
- R8.3 internal/brain/infra/brain_checkout.go Load, Correctness (message): the move-to-user hint matched the error text, so a nested `"common"` (in a project or under `user`) got it too. fixed, uncommitted (a field for the top-level key only)
- R8.4 internal/brain/app/status.go userStatus, Correctness (message): "never synced" showed for a file synced before, once the Brain had dropped every user setting. fixed, uncommitted (the prefix goes)
- R8.5 internal/brain/app/status.go userStatus, Correctness: with an unreadable state and no user settings, status checked the file for links while sync leaves it alone, hiding "state unknown". fixed, uncommitted
- R8.6 internal/brain/domain/manifest.go mode, Correctness (message): at user level, the `auto`/`bypassPermissions` refusal said "does not take effect from a project's settings: set it in ~/.claude/settings.json". fixed, uncommitted (one text for both places; brain.md row says nerve holds neither)
- R8.7 internal/brain/app/user_settings_test.go, Tests: no test of `setting rm --user` refusing a bad or unknown user file before it pushes, nor of `--user` on a value the Brain already holds syncing the file. fixed, uncommitted
- R8.8 docs/brain.md:78-80, Docs: "the only file nerve writes outside a listed project" is false (machine file, state, cache); "the only place nerve carries the Brain outside a listed project". fixed, uncommitted
- R8.9 docs/brain.md:81-82 and cmd/nerve/skill/SKILL.md, Docs: "a project's own value wins" holds for one-value keys only; lists combine (checked at code.claude.com). fixed, uncommitted (brain.md and the skill)
- R8.10 upgrade path, Docs: an old nerve meeting a migrated Brain says `unknown key "user"`; no user doc names the move or upgrading every machine, and release notes are generated without the BREAKING CHANGE footer. open: release notes drafted for the next release, to publish by hand
- R8.11 docs/adr/0008:20, Docs: says `common` can turn claude.ai skills off in listed projects, with no status line; ADR 0019's Status does not name it. fixed, uncommitted (ADR 0008 status line, named in ADR 0019)
- R8.12 internal/brain/infra/brain_checkout.go, Docs/usability: the `common` refusal names only the move to `user`, not to the projects that need it. fixed, uncommitted
- R8.13 internal/brain/app/events.go, Record: R7.21 split only EvSynced and EvUpToDate; EvDropped still uses Project "". settled: kept, as before change 4
- R8.14 internal/brain/domain/manifest.go Refusals, Design: the closure branches on `flag == "--user"`, a domain rule keyed on CLI text; pass a bool or the cause. fixed, uncommitted (the closure takes the project, "" for user)
- R8.15 internal/brain/app/settings.go refusal and domain Refusals, Design: two parallel WrittenByNerve-and-user switches; one domain function returning the cause clause would let OnlyInProjects and ShareNerves be unexported. fixed, uncommitted (domain NerveWritesIt; both constants gone)
- R8.16 internal/brain/app/status.go driftEvent, Design: `flag` and `drop` always come as a pair built by each caller; derive drop from flag, or pass one target value. fixed, uncommitted (drop derived from the flag)
- R8.17 internal/brain/app/status.go userStatus and sync.go syncUser, Design: both write the "Brain never gave it any" guard; one helper would hold it. fixed, uncommitted (userTarget)
- R8.18 internal/brain/app/sync.go userFile and throughLink, Design: the same LinkTarget loop and message; a shared refuseLink helper. fixed, uncommitted (firstLink)
- R8.19 internal/brain/infra/machine_files.go userState, Design: repeats treeState's Settings and Personal fields; embed one in the other. fixed, uncommitted (treeState embeds userState; the file format is unchanged)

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
- R7: Reconcile with the Drift type held over 200,000 random triples: every drift key is a change, Brain differs from File, a second run is stable (K1 aside).
- R7: UserWant is nil for no user settings; Want leaves user settings out; null under `user.settings` is refused with its path.
- R7: `--user` setting commands check the user file before fetching or pushing, on the already-held path and on rm too; a refused key changes nothing.
- R7: nerve refuses as the user file a linked `~/.claude`, a linked or dangling settings.json, a directory, invalid JSON and a non-object; HOME unset fails clearly; a new file is 0600, an existing one keeps its mode.
- R7: `common` alone or beside `user` is refused; `"user": {}`, null settings and null user load; `state/user.json` stays out of the checkout states.
- R7: `--user` is refused by every command but setting set, add and rm; with `--project` it is refused; `setting rm --all` is refused; help matches behaviour.
- R7: callers of every changed signature are updated; CI references nothing that changed; GLOSSARY already holds User settings and Project settings.
- R8: settingPrecheck refuses `--user` with `--project`, an unknown home, a linked `~/.claude` or file and a dangling link before fetching or pushing; `--user` never syncs the checkout here.
- R8: syncUser's guard, first sync, the Brain dropping every user setting, and read, write and save errors behave; a full sync reports a user-file failure once and still syncs every checkout.
- R8: driftEvent's fix commands carry `--user`, `--project <name>` or nothing, and run as printed; EvProblem without a Path prints no stray ": ".
- R8: Refusals and refusal texts at both places are pinned by tests; UserWant fills `{{brain}}` in values only; big numbers round-trip through the user file and its state.
- R8: a Brain with `common` fails every command with the move; a migrated Brain moves `common`'s values from each checkout to the user file at the next full sync; old state files read.
- R8: help matches behaviour; CI files reference nothing that changed; README, sync.md, core.md, CLAUDE.md, GLOSSARY, backlog and the skill agree on full sync, `--here` and `--user`.

# Plan: user settings, project settings, and a sync that overwrites

Status: done, 2026-12-15; user settings are ADR 0019, the overlay's end ADR 0017, and drift ADR 0018. Words are those of [GLOSSARY.md](../../GLOSSARY.md), which already holds the new ones. Ideas left out go to the [backlog](../backlog.md).

## Why

nerve kept every setting out of `~/.claude/settings.json`, on the belief that a user-level value overrides a project's. Claude Code does the reverse: for a key with one value, the project's `settings.local.json` wins. So:

- `common` was nerve doing by hand what Claude Code does itself. It goes, for user settings.
- With two files and no merging, nerve compares and resolves nothing between them.
- Kept drift and the local overlay were the rest of that comparing. They go too.

## Decisions

### Two kinds of settings

- The Brain holds **user settings** under `user.settings`, and **project settings** in each project's entry.
- User settings go to `~/.claude/settings.json`. Project settings go to the checkout's `.claude/settings.local.json`. nerve never writes one kind into the other's file.
- Only settings go to user level. Skills, agents, hooks and plugins stay per project.
- One allow-list serves both kinds. `check` holds `user.settings` to the rules of a project's.
- A user-level `permissions.deny` can't be lifted by a project. nerve allows it: it is the user's to judge. The docs and the nerve skill say so.
- `common` is refused like any unknown key. No migration code.

```json
{
  "user": {
    "settings": {"model": "opus"}
  },
  "projects": {
    "billing": {
      "settings": {"outputStyle": "concise"}
    }
  }
}
```

### Commands

- `setting set`, `add` and `rm` take `--user` where they took `--common`. `--user` works from any folder.
- `setting rm --all` goes. `--all` stays for skills, agents, hooks and plugins.
- A `--user` command pushes, then writes the user's file at once.
- A full `nerve sync` writes the user's file, then each checkout. `nerve sync --here` leaves the user's file alone.
- `setting set` and `setting add` refuse a key the Brain doesn't allow. The message names both ways out: `nerve allow add`, or writing it in the file by hand.

### A sync overwrites drift

- Commands that change `brain.json` push at once, as before. A sync still refuses to drop the Brain's unpushed work without `-f`.
- A sync writes every setting the Brain sets, even where the file differs, and reports each value it overwrote, old beside new.
- This holds at first contact too: `project add` on a checkout that has settings, and a machine's first full sync of the user's file.
- A command that syncs a file overwrites all its drift: a listing command for the checkout here, a `--user` command for the user's file.
- `status` and the session report show drift with both fixes: `nerve sync` drops it, `nerve setting set` keeps it.
- `sync -f` only drops the Brain's unpushed work.
- Lists go item by item. A sync puts back each item the Brain sets, removes each item nerve wrote that left the Brain, and keeps every other item as personal.
- A setting that leaves the Brain is removed only while it holds what nerve wrote. Changed since, it stays as a personal setting, reported once.
- nerve no longer records what a file held before its first write. A value equal to the Brain's is nerve's.

### No local overlay

- nerve stops reading `overlays/`, and leaves the files there.
- A key the Brain doesn't allow is a personal setting: the user writes it in the file, and nerve keeps it.
- On a machine with an overlay, the next sync removes the values the overlay had written. They are copied back by hand.

### The user's file

- nerve touches only the keys the Brain sets. The rest is personal.
- nerve writes only `~/.claude/settings.json`. It ignores `CLAUDE_CONFIG_DIR` and other config folders.
- Every machine gets user settings at a full sync. There is no switch per machine.
- A file that is a link, or under a linked `~/.claude`, or that isn't valid JSON, is a problem of that file alone. A full sync reports it and still syncs every checkout. A `--user` command refuses up front, before it pushes.
- A missing file is made, with `~/.claude`, only when the Brain holds user settings.
- The session report stays a hook in listed projects. It adds the user's file: its drift, and what waits for a sync. `nerve status` outside a listed checkout shows the user's file alone.

### Git over a network that drops connections

- git can't bound a connect over HTTPS, and retries only on HTTP status codes. So nerve bounds and retries each attempt itself.
- `fetch`, `push` and `ls-remote` get up to three attempts within the command's budget. An attempt the remote has not answered within 15 s is stopped and tried again. Once the remote answers, the attempt may take what is left. The third attempt waits for the whole of it.
- git's packet trace, on a spare file descriptor, tells when the remote has answered.
- When no attempt got an answer, the message says the remote didn't answer, and how many times. When the remote answered but the command didn't finish, it says so.
- Other git commands keep one attempt.

## Work

Four changes, in this order. Each is test first, in its own commit, with the docs it makes wrong.

1. **`fix:` git retries a stalled connection.**
   - Test: `infra` tests on a remote whose first connection never answers and whose second is served, for each of the three commands.
   - Test: a remote that answers at once and sends its pack slowly keeps its attempt.
   - Deletes `git-network-stalls.md`. The commit message sums up its cause.
2. **`feat!:` a sync overwrites drift.** ADR 0018, superseding parts of ADR 0014 and ADR 0016.
   - Cuts kept drift, "what a command names wins", `-f` for drift, and the record of what a file held before.
   - core.md: "All conflict fails…" becomes "A conflict in the brain fails and returns a failure message with diff".
   - Backlog: drops "A drift resolver".
3. **`feat!:` drop the local overlay.**
   - Cuts the overlay port, its adapter, and the overlay branch of `setting set`, `add` and `rm`.
   - not-bugs: drops the overlay items.
4. **`feat!:` user settings replace `common`.** ADR 0017, superseding parts of ADR 0003 and ADR 0005, and recording the overlay's end.
   - A port in `app` for the user's file, then its adapter in `infra`.
   - core.md: "…common for all projects" becomes "non sensitive settings: the user's, and each project's"; "sync override the project…" becomes "sync overrides the user's settings and the project with what is on the brain".
   - CLAUDE.md: "never at user level" becomes true of everything but user settings.
   - Backlog: adds a switch per machine, other config folders, and values Claude Code takes only at user level. Narrows "User-level opt-in" to what is left, such as keybindings. Trims `common` and the overlay out of "Importing a checkout's settings".

## Migration

None in code. After change 4, in each Brain:

- Rename `common` to `user` in `brain.json`, or move its settings to the projects that need them, then `nerve push`.
- Run `nerve sync`. Settings nerve wrote from `common` leave each checkout. User settings arrive in `~/.claude/settings.json`, over any value already there for the same key.

## Checked

Against Claude Code's docs and git's sources, on 2026-12-15:

- Precedence for a key with one value: managed, command line, `.claude/settings.local.json`, `.claude/settings.json`, then `~/.claude/settings.json`. ([settings](https://code.claude.com/docs/en/settings.md#settings-precedence))
- Lists such as `permissions.allow` combine across files. A deny from any file beats an allow. ([permissions](https://code.claude.com/docs/en/permissions.md#settings-precedence))
- Hooks from every file all run. A project can't turn off a user-level hook. ([hooks](https://code.claude.com/docs/en/hooks.md))
- `/model` saves to `~/.claude/settings.json`. Output style and "don't ask again" approvals go to `.claude/settings.local.json`.
- `permissions.defaultMode` as `auto` or `bypassPermissions` works only at user level.
- No released git bounds an HTTPS connect. `http.lowSpeedLimit` and `http.lowSpeedTime` apply only once data flows. ([curl](https://github.com/curl/curl/blob/master/docs/cmdline-opts/speed-time.md))
- git's `http.maxRetries` reacts to HTTP status codes, never to a connect that fails.

Not confirmed: where `/effort` writes, and whether object settings such as `attribution` merge key by key across files.

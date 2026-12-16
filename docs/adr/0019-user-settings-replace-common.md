# User settings replace common

Status: accepted, 2026-12-15. Supersedes, in [ADR 0005](0005-projects-opt-in.md), "nothing is carried everywhere" for settings, in [ADR 0003](0003-generated-layered-settings.md), the common layer of a project's settings, and amends [ADR 0008](0008-drop-claude-ai-accounts.md)'s use of `common` for `syncClaudeAiSkills`, [ADR 0011](0011-json-files.md)'s `common` key and [ADR 0014](0014-listing-commands-sync-here.md)'s `--common` and `--all` for settings. Records the decision of [the user settings plan](../plans/user-settings.md).

## Context

[ADR 0005](0005-projects-opt-in.md) kept nerve out of user level: what is carried there is hard to see and hard for a project to undo, deny rules from every level combine, hooks from every level all run, and a personal skill shadows a project's. That holds for skills, agents, hooks and plugins.

For settings it holds less. Claude Code [takes the value from the highest level that sets a key](https://code.claude.com/docs/en/settings), and the project's `.claude/settings.local.json` is above the user's file, so a project undoes a user value by setting its own. Lists such as `permissions.allow` combine across files. Only a deny is beyond a project's reach: ["If a tool is denied at any level, no other level can allow it"](https://code.claude.com/docs/en/permissions). And nerve can make the user's file visible, in `status` and the session report.

So `common`, merged by nerve into every project's file, did by hand what Claude Code does itself, and made each project's file carry settings that are not the project's. It also needed rules to tell what a project gives from what `common` gives: a check for project values that repeat `common`, `--all` to remove from both, and drift fixes that named where a value came from.

## Decision

- **The Brain holds user settings** under `user.settings`, and project settings in each project's entry. `common` is refused like any unknown key, with no migration code.
- **User settings go to `~/.claude/settings.json`**, and project settings to the checkout's `.claude/settings.local.json`. nerve never writes one kind into the other's file, and merges nothing between them.
- **Only settings go to user level.** Skills, agents, hooks and plugins stay per project.
- **One allow-list serves both kinds.**
- **A full `nerve sync` writes the user's file** on every machine, over drift, keeping the user's own settings, as in a checkout. `nerve sync --here` leaves it alone. A missing file is made only when the Brain holds user settings.
- **`setting set`, `add` and `rm` take `--user`** where they took `--common`, from any folder. A `--user` command pushes, then writes the user's file. `setting rm --all` goes.
- **A file that is a link, in a linked `~/.claude`, or not a JSON object, is a problem of that file alone.** A full sync reports it and still syncs every checkout; a `--user` command refuses it before it pushes.
- **nerve writes only `~/.claude/settings.json`**, whatever `CLAUDE_CONFIG_DIR` says.
- **`status` and the session report show the user's file**: what waits for a sync, and its drift.

## Consequences

- A user-level `permissions.deny` cannot be lifted by a project. nerve allows it: it is the user's to judge, and the docs and the nerve skill say so.
- Values Claude Code takes only from the user's file, such as `"bypassPermissions"`, stay refused, since one rule serves both kinds.
- Each Brain moves `common` to `user`, or to the projects that need it, by hand; the refusal of `common` names the move. Its next full sync takes the values `common` wrote out of each checkout.
- Claude Code reads `$CLAUDE_CONFIG_DIR/settings.json` when that variable is set, so a user who sets it does not get nerve's user settings. The backlog holds other config folders.

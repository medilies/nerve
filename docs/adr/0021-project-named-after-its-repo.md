# A project is named after its repo

Status: accepted, 2026-12-16. Supersedes "a project is named, never located" and "no remote enters the Brain" of [ADR 0005](0005-projects-opt-in.md), and "`project add` with no name names the project after the repo's folder" of [ADR 0012](0012-project-add-syncs.md).

## Context

A project had a name the user chose. With none given, `nerve project add` took the name of the folder that held the repo.

- A clone kept in a folder named otherwise got another project.
- Two repos in folders of one name, such as `api`, joined one project without a word.
- On a second machine, the user had to recall each project's name.

## Options

- **The repo's folder in the machine file**, for every worktree at once. A clone elsewhere is still another project.
- **The remote in the machine file only.** The Brain keeps a chosen name, so the second machine still asks for it.
- **The remote's URL in the Brain.** It holds the host, and may hold a user name or a token.
- **`<owner>/<repo>` in the Brain.** It is how people already name a repo, and how `sources` names one.

## Decision

- **A project's name is `<owner>/<repo>`, in lowercase**: the key of its entry in `brain.json`'s `projects`.
- **`nerve project add` reads it from the checkout's `origin` remote**: its path, with no `.git`, when that is an owner and a repo and no more. The host and the rest of the URL stay out of the Brain.
- **`nerve project add <owner>/<repo>` names it** for a repo with no `origin`, or whose `origin` is a path on this machine, or holds a longer path, such as a nested group's or Azure DevOps'. Taking its last two parts gave two repos one name, and one repo two names.
- **The machine file still lists each checkout with its project.** nerve writes only where `project add` ran, not in every clone of the repo ([ADR 0005](0005-projects-opt-in.md)).

## Consequences

- A Brain shows which repos its user works in, an employer's or a client's included. A public Brain publishes them.
- One repo cloned twice, in any folders and on any machine, is one project. So is one kept on two hosts under the same owner and name.
- A repo that is renamed, or moved to another owner, keeps its project until the user removes it and adds it again.
- A Brain or a machine file with a project named otherwise is refused, and the error says to rename it by hand.

# nerve

[![CI](https://github.com/medilies/nerve/actions/workflows/ci.yml/badge.svg)](https://github.com/medilies/nerve/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/medilies/nerve)](https://github.com/medilies/nerve/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/medilies/nerve)](go.mod)
[![License: MIT](https://img.shields.io/github/license/medilies/nerve)](LICENSE)

Your Claude setup, only where it's needed.

nerve carries your Brain, a git repo of your skills, agents, hooks and
settings, into the projects that list what they need from it. Only
your user settings go further, to your own `~/.claude/settings.json`.

- **Only where needed.** A project gets the skills, agents, hooks,
  plugins and settings it lists, so no context is wasted. Only your
  [user settings](docs/brain.md#brainjson), such as a model, go to
  `~/.claude/settings.json`, for every project.
- **Yours, not the team's.** A project's share lands in
  `.claude/settings.local.json` and in links git never sees. Teammates
  see none of it, and the team's own `.claude/` stays theirs.
- **One source of truth.** `brain.json` says what each project gets.
  A command that changes it takes the remote's first, then pushes the
  change as one commit, so every machine reads the same file.
- **Explicit.** nerve changes a project only when a command says so:
  sync, update, and the commands that change what it gets. Each session
  starts with a report of what waits for a sync, and of drift.
- **Revoke everywhere.** Take a skill out of every project with one
  command; this checkout drops it at once, and each other one at its
  next sync.
- **The Brain wins.** A setting the Brain sets is written as the Brain
  holds it, over any [drift](docs/sync.md#drift). A setting the Brain
  does not set, such as an approval, is kept. A link that goes missing is
  made again.
- **Pinned.** Third-party skills sit at a commit. `nerve update` shows
  which of their files changed as it moves the pin, then syncs the
  project here. `--dry-run` shows the same, and moves no pin. See
  [sources](docs/brain.md#brainjson).
- **Only allowed settings in the Brain.** It holds the settings nerve
  allows, and those you allow. Write any other in the checkout's settings
  file yourself: nerve keeps it there. What you allow is yours to keep
  free of secrets.
- **Ask Claude.** In a listed project, `/nerve` says where things stand,
  and does the rest with you: "use my Go stack here".

## A Brain

A git repo you own: `brain.json`, with your own skills, agents and hook
scripts beside it. `brain.json` says what each project gets:

```json
{
  "projects": {
    "acme/billing": {
      "skills": ["go-stack"],
      "plugins": ["gopls-lsp@claude-plugins-official"],
      "settings": {"model": "opus"}
    }
  }
}
```

[The Brain](docs/brain.md) has the whole layout and every key.

## Install

### Linux and macOS

[![Linux](https://img.shields.io/badge/Linux-amd64%20%7C%20arm64-FCC624?logo=linux&logoColor=black)](https://github.com/medilies/nerve/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Intel%20%7C%20Apple%20silicon-000000?logo=apple&logoColor=white)](https://github.com/medilies/nerve/releases/latest)

Download a binary from the
[latest release](https://github.com/medilies/nerve/releases/latest)
onto your `PATH` as `nerve`.

### From source

![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)

```sh
go install github.com/medilies/nerve/cmd/nerve@latest   # puts nerve in ~/go/bin
```

### Then, on each machine

nerve needs git 2.31 or later. It runs on Linux and macOS, not Windows.

1. Clone your Brain: a git repo with a `brain.json` at its root. No
   Brain yet? Create an empty repo for it on your git host, then:

   ```sh
   git clone <your-brain-repo> ~/dev/brain
   cd ~/dev/brain
   echo '{}' > brain.json
   git add brain.json && git commit -m "start the Brain"
   git push -u origin HEAD
   ```

2. Tell nerve where it is:

   ```sh
   nerve init ~/dev/brain
   ```

3. Have git ignore the file nerve writes in each project, in every repo:

   ```sh
   mkdir -p ~/.config/git
   echo '**/.claude/settings.local.json' >> ~/.config/git/ignore
   ```

## Usage

```sh
nerve project add                    # list this checkout as the project its repo names, acme/billing say, and sync it
nerve push                           # commit the Brain's own files, such as a new skill, and push them
nerve skill add go-stack tdd         # give it skills, linked here at once; agent, hook and plugin work the same
nerve setting set model opus         # a setting for it; --user for your user settings
nerve setting add permissions.allow "Bash(make test)"   # one more item in a list
nerve sync --here                    # make the Brain its remote's, then carry it to this checkout
nerve status                         # where it stands: what waits for a sync, links, drift
nerve skill rm go-stack --all        # take a skill out of every project
nerve setting add --user permissions.deny Cron   # deny a tool in every project
nerve allow add statusLine           # let the Brain hold a setting nerve does not allow itself
nerve update                         # show how third-party skills changed, move their pins, sync here
nerve sync                           # your user settings, and every checkout on this machine
nerve check                          # validate the Brain, as its CI does
```

A command that acts on one project, such as `skill add` or
`setting set`, acts on the one around the working directory;
`--project <owner>/<repo>` names another. It then syncs the checkout here,
when the change reaches it. With `--user`, a setting command acts on
your user settings from any folder, then writes
`~/.claude/settings.json`. `nerve push` sends what other
commands do not, such as a new own skill, and `nerve sync` refuses to
drop what was not pushed, unless `-f`. A line that needs action ends
with the command that resolves it. On a terminal, the output is in color;
`NO_COLOR=1` turns that off. A settings key that holds a dot goes in
double quotes: `enabledPlugins."x@y.z"`. `nerve help` lists every
command.

## Documentation

- [The Brain](docs/brain.md): `brain.json`, projects, sources, hooks, user settings, this machine
- [Syncing](docs/sync.md): what sync writes, push, the session report, drift, revoking, the team's own
- [Glossary](GLOSSARY.md): the words nerve uses
- [Decisions](docs/adr/) and [what is left out](docs/backlog.md)
- [Development](docs/development.md): building, testing, architecture

# Review record: main

Target: main. Last reviewed commit: 587dc4b, with no uncommitted changes.

## Rounds

- Rounds 1 to 10, 2026-12-15 and 2026-12-16: every finding fixed, dropped or settled. The fixed ones, and what each round checked, are in this file at 79cc115.
- Round 12, 2026-12-16, fast, the fixes of R11.1 to R11.12 alone, ship; 1 finding, fixed in 587dc4b without another round. Round 11 was deep, on 79cc115..614b4ac and what became 587dc4b: 16 findings, 12 fixed there.

## Settled decisions

## Findings

- R11.13, GLOSSARY.md (Project), ubiquitous language: Project keeps `_Avoid_: repo` while its entry and the CLI say `<owner>/<repo>`; the glossary has no word for a project's repo. open
- R11.14, CLAUDE.md ("A project is named after its repo") and docs/not-bugs.md ("A repo renamed, or moved to another owner"), docs: each restates ADR 0021 or docs/brain.md. open
- R11.15, `Manifest.Validate` and `Refusals` in domain/manifest.go, app/allow.go, app/check.go, readability, low: a name holding a dot prints `projects.acme/node.js.settings.model`, which reads as a dotted key path. open
- R11.16, `AddProject` in internal/brain/app/project.go, design, low: the origin is read before the listed check, so a bare `nerve project add` in a checkout listed under a given name, with no origin, asks for a name and no longer says `already listed`. open
- Pre-existing: K1.

For the user to confirm, as choices of 587dc4b they have not stated: names in lowercase; `origin` alone; a name given wins over `origin`.

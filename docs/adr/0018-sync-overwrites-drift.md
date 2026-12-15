# A sync overwrites drift

Status: accepted, 2026-12-15. Supersedes, in [ADR 0016](0016-drift-never-fails.md), "What a command names wins here"; in [ADR 0010](0010-brain-toml-in-step.md), `-f` overwriting drift at `sync`; in [ADR 0005](0005-projects-opt-in.md), a revoked key changed since being kept as drift, a checkout's existing value the Brain sets otherwise being drift, and `project rm` keeping a value the checkout had before nerve. Records the decision of [the user settings plan](../plans/user-settings.md).

## Context

nerve kept drift: a setting the Brain sets, changed in a checkout, stayed as it was until `-f`, or until a command named it. That needed:

- a comparison of the file, what nerve last wrote and the Brain, with a rule for each case;
- a record of what each file held before nerve first wrote it, so `project rm` could leave it;
- the settings each command named, carried down to the sync it runs;
- drift as a kept state in every report, with fixes that worked from every place.

The Brain is the source of truth, and a command that changes `brain.json` pushes it at once. A change kept only in one checkout is the one thing that does not conform to the remote.

## Decision

- **A sync writes every setting the Brain sets**, over what the checkout holds, and reports each value it overwrote beside the new one. This holds at nerve's first write too.
- **A command that syncs a checkout overwrites all its drift**, not only the setting it names.
- **Drift is what the next sync overwrites.** `status` and the session report name it, with the command that keeps it (`nerve setting set`, which pushes) and the one that drops it (`nerve sync`).
- **`sync -f` only drops the Brain's work not pushed.**
- **A list stays item by item.** The Brain's items are written, an item nerve wrote that left the Brain goes, and every other item, such as an approval, stays personal.
- **A setting that leaves the Brain goes while it holds what nerve wrote.** Changed since, it stays, as a personal setting.
- **nerve no longer records what a file held before.** A value the Brain sets is nerve's once written, even where the checkout held it before.

## Consequences

- `/model` or `/config` in a listed checkout lasts until the next sync, unless kept with `nerve setting set`.
- `project rm` takes out a value the checkout held before nerve, when the Brain set it the same.
- State files no longer hold `before`; an old one's is ignored.

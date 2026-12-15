# No local overlay

Status: accepted, 2026-12-15. Supersedes the local overlay of [ADR 0003](0003-generated-layered-settings.md), [ADR 0005](0005-projects-opt-in.md) and [ADR 0009](0009-explicit-verbs.md). Records a decision of [the user settings plan](../plans/user-settings.md).

## Context

A setting the Brain does not allow went to a local overlay, a file per project on one machine, laid last over the Brain's settings. It was a third layer nerve merged and resolved against the Brain: setting a key in the Brain dropped the overlay's value for it, `setting rm` took it out of both, drift had to say which layer gave a value, and `project rm` kept the overlay and said where. Claude Code already keeps a value that is only this checkout's: in `.claude/settings.local.json`, where nerve keeps every setting the Brain does not set.

## Decision

- nerve reads no overlay. `overlays/` files a machine has are left as they are.
- `setting set` and `setting add` refuse a key the Brain does not allow, and name both ways out: `nerve allow add`, or writing it in the checkout's `.claude/settings.local.json` by hand.
- A key the user writes there is a personal setting: nerve keeps it.

## Consequences

- On a machine with an overlay, the next sync removes the values it wrote from the checkout's file, since the Brain does not set them. Copy them back by hand.
- `brain.json` refusals name `nerve setting rm` to take a setting out, rather than moving it to an overlay.

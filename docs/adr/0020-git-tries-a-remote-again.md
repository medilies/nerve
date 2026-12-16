# git tries a remote again until it answers

Status: accepted, 2026-12-15.

## Context

nerve runs git under a bound: two minutes, or 30 seconds for the fetch of a sync. A network may drop one connection and take the next, and git has no setting that bounds a connect. So one connect that hung cost the whole bound, then failed.

Stopping every attempt at 15 seconds was tried first. It also stopped a fetch that was slow but working: a Brain fetch that needs 20 seconds then failed every time.

## Decision

- **`fetch`, `push` and `ls-remote` get up to three attempts** within the caller's bound. Every other git command keeps one attempt.
- **An attempt is tried again only while the remote has not answered** within 15 seconds. Once it answers, the attempt may take what is left of the bound. The last attempt waits for the whole of what is left.
- **nerve sees the answer in git's packet trace**, `GIT_TRACE_PACKET`, read from a pipe at fd 3: the first packet traced is the answer.
- **The user's git traces do not reach the git nerve runs.** `GIT_TRACE*` variables leave its environment, and the `GIT_TRACE2` ones are set to 0, which also turns off the trace2 targets of a git config. One aimed at fd 3 would read as the remote's answer.

## Consequences

- Trying again is safe: an attempt with no answer sent nothing.
- A two-minute bound gives 15 seconds, 15 seconds, then 90 seconds; a 30-second bound gives 15 seconds, then the rest.
- Over `git://`, the first packet traced is git's own request. An attempt there is never tried again, and takes the whole bound.
- A remote that never answers fails with how long nerve waited and over how many attempts. One that answers and does not finish fails as not done.

# Known

- K1 internal/brain/domain/settings.go reconcileList: a file list with a duplicate item, such as `["x","x"]`, is written deduplicated, and its personal value differs between the first sync and the next. 2026-12-15. fixed, uncommitted (a list only the file has is left as it is)
- K2 internal/brain/app/settings.go RemoveSetting: `setting rm --user X` where only a project holds X says the user settings do not hold it, without naming the project (was `--common`). 2026-12-15. fixed, uncommitted (names each project that holds it, with its command)

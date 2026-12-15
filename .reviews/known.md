# Known

- K1 internal/brain/domain/settings.go reconcileList: a file list with a duplicate item, such as `["x","x"]`, is written deduplicated, and its personal value differs between the first sync and the next. 2026-12-15. open
- K2 internal/brain/app/settings.go removeSetting: `setting rm --common X` where only a project holds X says no common holds it, without naming the project. 2026-12-15. open

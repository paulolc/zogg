# AGENTS.md — zogg repository rules

- **CHANGELOG at every release:** `CHANGELOG.md` is updated in
  every release commit — features, fixes and adjustments, with
  backlog item numbers where they exist. No release without its
  changelog entry (Paulo, Dec 16, 2026).
- Semantic versioning for every release, fixes included.
- Backlog feature items are `BXX`; fixes and small adjustments
  queue unnumbered in `docs/backlog.md`'s "Next patch release
  queue". Backlog-only edits are not committed alone; they ride
  the next substantive commit.
- Source lives under `src/`; the glamour fork is vendored in
  `third_party/glamour/` and developed in its own repository
  (branch `glowex`), then re-vendored by copy-and-review.

# Changelog

## v3.0.0-alpha.2 — 2026-12-30

- Username follows ssh semantics: defaults to the
  running user, `-l`/`--user` overrides. No first-run
  prompt, no stored config.

## v3.0.0-alpha.1 — 2026-12-30

- First thin client: SSH to zogg.io, existing-key-first
  identity with generated-key pairing, `zogg-share`
  subsystem serving local files over reversed SFTP,
  PTY proxy with resize forwarding. Remote-only.

# Changelog

## v3.0.0-alpha.4 — 2027-01-01

- Session command renamed to `zogg-share`. Clients
  before alpha.4 no longer connect to zogg.io.
- Install script: `curl -fsSL https://zogg.io/install.sh | sh`
  installs the latest release to `~/.local/bin/zogg`,
  checksum verified.

## v3.0.0-alpha.3 — 2026-12-30

- Windows paths: custom SFTP handlers convert wire
  paths (`C:/Users/...`) to OS paths. The built-in
  server treated them as relative, so a passed file
  never opened and listings came back empty on Windows.

## v3.0.0-alpha.2 — 2026-12-30

- Username follows ssh semantics: defaults to the
  running user, `-l`/`--user` overrides. No first-run
  prompt, no stored config.

## v3.0.0-alpha.1 — 2026-12-30

- First thin client: SSH to zogg.io, existing-key-first
  identity with generated-key pairing, `zogg-share`
  subsystem serving local files over reversed SFTP,
  PTY proxy with resize forwarding. Remote-only.

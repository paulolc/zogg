# zogg

The thin client for [zogg.io](https://zogg.io).

`zogg Notes/note.md` opens your local Markdown on
zogg.io, seamlessly over one SSH connection. This client
serves your local filesystem to zogg.io over a reversed
SFTP channel and proxies your terminal; wherever you
walk on zogg.io, it reads and writes there. It contains
no Markdown parser or editor.

## Install

    curl -fsSL https://zogg.io/install.sh | sh

Linux and macOS, amd64 and arm64. Installs the latest
release to `~/.local/bin/zogg`, checksum verified, no
sudo. Re-run to upgrade. Set `ZOGG_INSTALL_DIR` to
install elsewhere, `ZOGG_VERSION` to pin a version.

## Usage

    zogg [-l NAME] [path]

An existing SSH key (`~/.ssh/id_ed25519` and friends) is
used if present. Otherwise zogg generates its own key in
its config directory; register it with a pairing code
issued in an authenticated session:

    ssh <name>@zogg.io pair-code
    zogg --user <name> --pair CODE

Version 3.0.0-alpha.4. Protocol version 1, negotiated
independently of release numbers.

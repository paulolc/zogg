# zogg

The thin client for [zogg.io](https://zogg.io).

`zogg Notes/note.md` opens your local Markdown in zoggt
(the thick zogg: parser, renderer, editor) running on
zogg.io, seamlessly over one SSH connection. This client
serves your local filesystem to zoggt over a reversed
SFTP channel and proxies your terminal; wherever you
walk in zoggt, it reads and writes there. It contains no
Markdown parser or editor.

Remote-only by design: local use is `zoggt` itself.

## Usage

    zogg [--user NAME] [path]

An existing SSH key (`~/.ssh/id_ed25519` and friends) is
used if present. Otherwise zogg generates its own key in
its config directory; register it with a pairing code
issued in an authenticated session:

    ssh <name>@zogg.io pair-code
    zogg --user <name> --pair CODE

Version 3.0.0-alpha.1. Protocol version 1, negotiated
independently of release numbers.

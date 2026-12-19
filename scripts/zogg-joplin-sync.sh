#!/bin/sh
# Periodic sync for zogg's dedicated Joplin profile
# (v2.12.2). `joplin server start` does not sync on its
# own — no Synchronizer activity was observed in server
# mode despite sync.interval=300, and the CLI offers no
# server sync option — so a systemd timer runs this
# script every 15 minutes: stop the API service, sync
# the profile, restart the service. The trap restarts
# the service even when the sync fails or the script is
# terminated; the API downtime window is the sync
# duration (seconds to a few minutes). Zogg covers the
# window: notes drafts wait in the outbox, EXPLORE shows
# Joplin unreachable until refreshed.
#
# Runs as root (systemctl); the sync itself runs as
# pt103441, the profile owner. Never run a second
# Joplin CLI against the profile while the service is
# up — this script is the only sanctioned route.
set -u

restart_service() {
	systemctl start zogg-joplin.service
}
trap restart_service EXIT INT TERM

systemctl stop zogg-joplin.service

runuser -u pt103441 -- env HOME=/home/pt103441 \
	/usr/local/bin/joplin \
	--profile /home/pt103441/.config/joplin-zogg sync
status=$?
echo "zogg-joplin-sync: sync exit status $status"
exit "$status"

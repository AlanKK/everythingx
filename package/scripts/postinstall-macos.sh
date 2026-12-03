#!/bin/bash
# Runs as root after the pkg payload is laid down. Mirrors install.sh:
# create the data dir, fix plist ownership, then (re)register and start the
# launchd daemon. Must exit 0 or the installer reports failure, so the
# launchctl calls are best-effort.
set -u

PLIST=/Library/LaunchDaemons/com.github.alankk.everythingxd.plist
LABEL=com.github.alankk.everythingxd

echo 'Creating data directory /var/lib/everythingx'
mkdir -p /var/lib/everythingx

# Settings file. The pkg ships only a template; never overwrite the user's
# copy, which holds their monitor_path and exclude settings.
CONF=/usr/local/etc/everythingxd.conf
if [ ! -e "$CONF" ]; then
    echo "Installing settings file $CONF"
    mkdir -p /usr/local/etc
    cp /usr/local/share/everythingx/everythingxd.conf.default "$CONF"
    chmod 644 "$CONF"
fi

echo 'Setting launchd plist ownership'
chmod 644 "$PLIST"
chown root:wheel "$PLIST"

echo 'Registering and starting service with launchd'
# Tear down any previous instance first so bootstrap does not fail on upgrades.
launchctl bootout   system "$PLIST" >/dev/null 2>&1 || true
launchctl bootstrap system "$PLIST" || true
launchctl start "$LABEL" || true

echo 'Installation complete. See /var/log/everythingxd.log for logs'
exit 0

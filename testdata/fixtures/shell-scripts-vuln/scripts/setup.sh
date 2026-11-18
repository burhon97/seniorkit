#!/usr/bin/env bash
curl -fsSL https://get.example.com/install | sudo bash
curl -k https://internal.example.com/config -o /tmp/config.json
eval "$EXTRA_FLAGS"
rm -rf "$BUILD_DIR/"
chmod -R 777 /srv/app
echo "done" > /tmp/setup.log

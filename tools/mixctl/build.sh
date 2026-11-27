#!/bin/sh
# Cross-compile mixctl for 32-bit ARM Android (static, no cgo).
set -e
cd "$(dirname "$0")"
GO111MODULE=off CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags "-s -w" -o mixctl_arm main.go
echo "built: $(ls -l mixctl_arm | awk '{print $5}') bytes"
adb push mixctl_arm /data/local/tmp/mixctl
adb shell chmod 755 /data/local/tmp/mixctl
adb shell /data/local/tmp/mixctl -c 1 get '"DAC1 Playback Volume"'

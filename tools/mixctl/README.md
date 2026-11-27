# mixctl — write ALSA mixer controls on Android when `tinymix` can't

A single-file Go tool (~300 lines, no cgo, no libasound) that opens
`/dev/snd/controlC<N>` and issues `SNDRV_CTL_IOCTL_ELEM_{LIST,INFO,READ,WRITE}`
itself. Written because the `tinymix` shipped with the ROM has a broken `set`
subcommand (argument count off by two, see
[../../docs/03-pitfalls.md](../../docs/03-pitfalls.md#2-tinymix-set-is-broken-argument-count-off-by-two)).

## Build

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o mixctl_arm main.go
adb push mixctl_arm /data/local/tmp/mixctl && adb shell chmod 755 /data/local/tmp/mixctl
```

The result is a static ~1.3 MB ARM binary; it runs on Android's kernel directly
(no bionic needed) and needs root to open the control device.

## Use

```sh
mixctl -c 1 list [pattern]        # all controls, optional substring filter
mixctl -c 1 info "NAME"           # type, count, enum items, min/max/step
mixctl -c 1 get  "NAME"           # e.g. 5(BuiltinMic 48K-stereo+FFP+NS)
mixctl -c 1 set  "NAME" V [V...]  # ENUM accepts index or exact name, BOOL accepts on/off
```

`-c` is the card number (`/proc/asound/cards`); on this device the codec is card 1.

## ⚠️ The struct sizes are vendor-specific

ALSA ioctl requests encode the struct size in the request number, and the kernel
matches the *full* number, so a wrong size fails silently-ish with `ENOTTY`.

| struct | upstream | Xiaomi mocha / kernel 3.10 (this tool's constants) |
|---|---|---|
| `elem_id` | 64 | 64 |
| `elem_info` | 272 (union at 80) | 272 (union at 80) |
| `elem_value` | 1216 (values at 64) | **712 (values at 72)** |

`elemValSize` / `elemValOff` at the top of `main.go` are the two knobs to change
for a different kernel. To find the right values, sweep the size field and keep
the first one that returns 0:

```sh
# read-only probe; never probe with ELEM_WRITE, it writes garbage
mixctl -c 1 probe "DAC1 Playback Volume"
```

`probe` only issues `ELEM_READ`, so it cannot damage a control.

## Known-good checks

```sh
mixctl -c 1 get "DAC1 Playback Volume"    # 175, 175 on a fresh boot
mixctl -c 1 info "DSP Function Switch"    # 10 enum items, [5] = BuiltinMic 48K-stereo+FFP+NS
```

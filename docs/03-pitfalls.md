# Four traps that look like broken hardware

## 1. `tinymix get` lies about ENUM values

On this ROM, `tinymix_mocha -D 1 get "DSP Function Switch"` prints **every enum
item name concatenated**:

```
DisableBuiltinMic AEC-2micBuiltinMic ezAEC-2mic...BuiltinMic 48K-stereo+FFP+NS...
```

Read as a value, the first word looks like `Disable`, so a previous investigation
concluded "the HAL never sets the DSP switch". It was set all along — to
`5 = BuiltinMic 48K-stereo+FFP+NS`. Use `mixctl info/get`, which prints
`5(BuiltinMic 48K-stereo+FFP+NS)`.

**Lesson:** never infer a control's value from a tool's pretty-printer; read the
raw value with a second implementation.

## 2. `tinymix set` is broken: argument count off by two

```
$ tinymix_mocha -D 1 set "DRC Pre Boost" 12
Error: 3 values given, but control only takes 1
$ tinymix_mocha -D 1 set "DAC1 Playback Volume" 175 175
Error: 4 values given, but control only takes 2
```

The reported count is always `argc - 1` where it should be `argc - 3`, so a
1-value control can never satisfy the check. No argument arrangement fixes it —
the binary is unusable for writing. Hence `mixctl`.

## 3. The kernel's ALSA struct sizes are not upstream's

`SNDRV_CTL_IOCTL_ELEM_READ/WRITE` are matched by the *full* ioctl number, size
included. On this vendor kernel:

| struct | upstream (32-bit) | **this kernel** |
|---|---|---|
| `snd_ctl_elem_id` | 64 | 64 |
| `snd_ctl_elem_info` | 272 (union at 80) | **272 (union at 80)** |
| `snd_ctl_elem_value` | 1216 (values at 64) | **712 (values at 72)** |

With the upstream layout every read/write returns `ENOTTY` ("inappropriate ioctl
for device"), which reads like a missing-capability error rather than a
"wrong sizeof" error. The values were found by brute-forcing the size field of
the ioctl request (128…2048, step 4) and looking for the first one that returns 0.
`ELEM_LIST`/`ELEM_INFO` work with upstream sizes, so only the value structs differ.

## 4. Stereo capture is mono, duplicated bit-for-bit

Left input routed to `BST2` and right to `BST4` should give two different capsules.
The recording came back with **correlation 1.000 and identical samples**, i.e. the
second channel is a copy of the first. Any "compare two mics" analysis on this
device is meaningless — check `corr(L,R)` first, before drawing conclusions from
channel differences.

### Bonus: two ways to capture silence and think it's a dead codec

* `DSP Function Switch = 0 (Disable)` → capture returns all zeros (the DSP is a
  required element of the record path on this codec).
* `Int Mic Switch = 0` (the default) → the route stays closed for a direct ALSA
  capture even though the capsule and PGA are fine.

Both produce a valid, header-correct WAV full of zeros. Always assert
`max(abs(sample)) > 0` before analysing.

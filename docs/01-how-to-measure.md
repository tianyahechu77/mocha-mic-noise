# How to measure a codec's noise suppression on an old Android device

Everything below is what actually worked on Android 10 / kernel 3.10 with a
Realtek RT5671 codec. Nothing here needs a working `AudioRecord` app, a compiler
on the device, or a GUI.

## 0. Requirements

* root shell over `adb` (`adb shell id` → `uid=0`),
* `tinycap_mocha` / `tinymix_mocha` (vendor tinyalsa tools) — `tinycap` is the only
  thing on the device that can push raw PCM straight from the ALSA node,
* a way to write mixer controls. The ROM's `tinymix_mocha set` is broken
  (see [03-pitfalls](03-pitfalls.md#1-tinymix-get-lies-about-enum-values)), so use
  [`mixctl`](../tools/mixctl).

## 1. Read the control map before touching anything

```sh
mixctl -c 1 list                     # all 205 controls on this card
mixctl -c 1 info "DSP Function Switch"
mixctl -c 1 get  "DSP Function Switch"
```

`info` prints the enum items one per line — this is the only way to get a
reliable index→name mapping (the ROM tool concatenates all names into one blob).

## 2. Build the capture route by hand

Opening the ALSA capture node directly does **not** give you a routed mic: the
vendor HAL normally sets these switches, and if it isn't running you capture
digital silence (all zeros, which looks exactly like "hardware dead"). Minimum
route for the built-in mic, card 1:

```sh
M=/data/local/tmp/mixctl
$M -c 1 set 'Int Mic Switch' 1                       # master mic switch, default OFF
$M -c 1 set 'RECMIXL BST2 Switch' 1                  # main capsule -> left record mixer
$M -c 1 set 'RECMIXR BST2 Switch' 1                  #   (BST4 = the second capsule)
$M -c 1 set 'Sto1 ADC MIXL ADC1 Switch' 1
$M -c 1 set 'Sto1 ADC MIXR ADC1 Switch' 1
$M -c 1 set 'DRC Switch' Enable
```

Sanity check the whole chain once with

```sh
$M -c 1 get 'DSP Function Switch'   # must not be 0/Disable, else capture = silence
$M -c 1 get 'DSP UL Mux'            # 0 = DSP, 1 = Bypass
grep '^001c' /sys/bus/i2c/devices/0-001c/codec_reg   # A/D gain, 2f = factory
```

## 3. Capture (and the `-T` trap)

`tinycap_mocha`'s `-T` (seconds) is **ignored** in this build — it records until
killed. Also, the file argument must come *before* the options:

```sh
tinycap_mocha /data/local/tmp/x.wav -D 1 -d 0 -c 2 -r 48000 -b 16 &
P=$!; sleep 6; kill -INT $P; wait $P      # SIGINT makes it rewrite the WAV header
```

If you see `Error capturing sample` and a 44-byte file, the capture path is
occupied or stale — `killall audioserver; sleep 2` and retry. Do **not** conclude
the mic is broken.

## 4. Change one variable at a time — and kill audioserver between runs

Changing `DSP Function Switch` **while** a stream is open tears the capture down
(`Captured 4294967295 frames`, empty WAV). Set the control, then

```sh
killall audioserver; sleep 2
```

then rebuild the route from step 2 and capture. The HAL's restored defaults may
differ from yours, which is why the route is re-applied every iteration.

## 5. Analyse

[`spectrum_report.py`](../tools/spectrum_report.py) prints RMS, clipped-sample
ratio and band-energy shares for one or more WAVs, pure stdlib:

```sh
python spectrum_report.py a.wav b.wav --bands 0-300 300-1000 1000-3000 3000-8000
```

Band *shares* are the useful metric here: absolute level changes with the room,
while "how much of the energy sits in 3–8 kHz" stays comparable.

## 6. Interleaved A/B, not sequential A/B

A quiet room is never quiet for a whole minute: in one run the same configuration
measured −44 dBFS and then −26 dBFS four seconds later because somebody spoke.
Alternate A/B/A/B/A/B in short (4 s) blocks and compare medians per pair; a
one-shot "before/after" comparison on this class of noise is worthless.

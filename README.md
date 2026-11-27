# Xiaomi Mi Pad 1 (mocha) — mic hiss investigation & a working ALSA control tool

**TL;DR** The microphone hiss on this 2014 tablet is *not* fixed by the codec DSP's
noise-suppression program. Measured: the "FFP+NS" firmware program only applies a
broadband ~3 dB attenuation and does not selectively suppress the 3–8 kHz hiss.
The noise lives in the microphone / analog front-end (≈30 dB above the codec's own
floor), which is what 10-year-old electret capsules sound like.

Side products that are more generally useful:

* [`tools/mixctl`](tools/mixctl) — a ~300-line Go tool that talks to
  `SNDRV_CTL_*` ioctls directly. It works where the ROM's `tinymix` cannot set
  anything, and it documents the **vendor-modified ALSA struct sizes** of this
  kernel (get them wrong and every read/write returns `ENOTTY`).
* [`docs/03-pitfalls.md`](docs/03-pitfalls.md) — four traps that will make you
  think the hardware is broken when it isn't.

## Device under test

| | |
|---|---|
| Device | Xiaomi Mi Pad 1 (`mocha`), NVIDIA Tegra K1 |
| ROM | LineageOS 17.1 (Android 10), kernel `3.10.108_Dargons10_V5.40` |
| Codec | Realtek **RT5671** on I²C `0-001c`, vendor driver with extra sysfs nodes (`codec_reg`, `index_reg`, `dsp_reg`) |
| Symptom | Loud, dull "shhh" (3–8 kHz dominated) in every recording; speech sounds distant |

## What was measured

All levels are dBFS, 48 kHz / 16-bit, A/D gain register `0x1C = 0x2f` (factory),
`DRC Pre Boost = 0`, ~6 s captures of a quiet room, band energy from a 1024-point
Hann-windowed FFT.

### 1. Every built-in-mic DSP program (`DSP Function Switch`)

| # | Program | RMS | clipped samples | 3–8 kHz share |
|---|---|---|---|---|
| 0 | `Disable` | silence (all-zero) | — | — |
| 1 | `BuiltinMic AEC-2mic` | −6.0 | 14.0 % | 62.6 % |
| 2 | `BuiltinMic ezAEC-2mic` | −3.5 | 32.3 % | 58.0 % |
| 3 | `BuiltinMic AEC-1mic` | −2.4 | 45.7 % | 49.7 % |
| 4 | `BuiltinMic ezAEC-1mic` | −2.0 | 51.2 % | 55.5 % |
| 5 | `BuiltinMic 48K-stereo+FFP+NS` (factory default) | −9.4 | 1.9 % | 56.7 % |

The factory default is already the best of the six; the AEC variants add 7–12 dB
and clip 14–51 % of samples. `Disable` makes capture return zeros — the DSP is a
mandatory element of this path, it cannot be switched off.

### 2. Does the NS program actually suppress anything?

Interleaved A/B (same route, same gain), `DSP UL Mux` toggled between `DSP` and
`Bypass`, three pairs to cancel out room drift:

| pair | DSP (FFP+NS) | Bypass | Δ level | Δ (3–8 kHz share) |
|---|---|---|---|---|
| 1 | −49.8 | −46.5 | −3.4 dB | +19.3 pt |
| 2 | −51.5 | −49.1 | −2.5 dB | −11.4 pt |
| 3 | −51.6 | −47.3 | −4.3 dB | +7.4 pt |
| median | **−51.5** | **−47.3** | **−3.4 dB** | no consistent direction |

⇒ ~3 dB of broadband attenuation, no band-selective noise suppression.
**Verdict: the codec DSP is not a fix for this hiss.**

### 3. Where the noise actually comes from

| capture input | RMS | 3–8 kHz share |
|---|---|---|
| floating input `BST1` (no capsule connected) | **−55.0** | 23.7 % |
| main mic `BST2`, `IN2 Boost = 0` | −53.4 | 39.6 % |
| main mic `BST2`, `IN2 Boost = 3` (factory) | **−25.5** | 59.6 % |

* The codec + ADC noise floor is −55 dBFS — 30 dB below what the mic path delivers.
* `IN2 Boost` (analog PGA, 0–8) buys ≈28 dB between step 0 and 3, and the hiss
  rises with the signal: **SNR does not improve with more analog gain**.

⇒ the hiss enters at the microphone / analog front-end, i.e. an aged electret
capsule, not the codec and not the digital domain.

## How the numbers were produced

See [`docs/01-how-to-measure.md`](docs/01-how-to-measure.md) for the exact
sequence (route setup with `mixctl`, `tinycap_mocha` quirks, why `audioserver`
must be killed between captures) and [`tools/spectrum_report.py`](tools/spectrum_report.py)
for the pure-stdlib band analyzer (no numpy needed).

## Not in this repo

Raw recordings are **not** published — they contain real room audio with people
talking. Everything needed to reproduce is here: the capture recipe, the tool,
the analyzer and the numbers.

## License

MIT (see [LICENSE](LICENSE)). The `mixctl` struct sizes are empirical properties of
*vendor* kernels, not of upstream ALSA — see the warning in its README before
reusing on another device.

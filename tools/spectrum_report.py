#!/usr/bin/env python3
"""Band-energy / noise-floor report for WAV captures. Pure stdlib, no numpy.

Why: on a noisy, drifting room the absolute level is nearly useless, but the
share of energy per band stays comparable between runs, which is what makes an
"A/B a DSP program" experiment readable.

Usage:
  python spectrum_report.py rec1.wav rec2.wav [--band 0-300] ... [-N 1024] [-s 1.2]

Outputs one line per file (left channel for stereo):
  rms dBFS, clipped-sample %, then "<lo>-<hi>Hz: share%"
"""

import argparse
import cmath
import math
import os
import sys
import wave
from array import array

DEFAULT_BANDS = [(0, 300), (300, 1000), (1000, 3000), (3000, 8000), (8000, 16000)]


def fft(a):
    """Iterative radix-2 FFT. Length must be a power of two."""
    n = len(a)
    a = list(a)
    j = 0
    for i in range(1, n):
        bit = n >> 1
        while j & bit:
            j ^= bit
            bit >>= 1
        j |= bit
        if i < j:
            a[i], a[j] = a[j], a[i]
    size = 1
    while size < n:
        ang = -math.pi / size
        wl = [cmath.exp(1j * ang * k) for k in range(size)]
        for i in range(0, n, size * 2):
            for k in range(size):
                u = a[i + k]
                v = a[i + k + size] * wl[k]
                a[i + k] = u + v
                a[i + k + size] = u - v
        size *= 2
    return a


def load(path, channel=0):
    with wave.open(path, "rb") as w:
        sr = w.getframerate()
        nch = w.getnchannels()
        frames = w.readframes(w.getnframes())
    samples = array("h")
    samples.frombytes(frames)
    if nch > 1:
        samples = samples[channel::nch]
    return samples, sr


def report(path, bands=DEFAULT_BANDS, n=1024, secs=1.2, channel=0):
    samples, sr = load(path, channel)
    if not samples:
        raise ValueError(f"{path}: empty")
    peak = max(abs(min(samples)), abs(max(samples)))
    if peak == 0:
        raise ValueError(f"{path}: all-zero capture (route closed or DSP disabled)")

    rms = math.sqrt(sum(v * v for v in samples) / len(samples))
    rms_db = 20 * math.log10(rms / 32768.0) if rms else float("-inf")
    clipped = 100.0 * sum(1 for v in samples if abs(v) >= 32767) / len(samples)

    use = samples[: int(secs * sr)]
    window = [0.5 - 0.5 * math.cos(2 * math.pi * i / (n - 1)) for i in range(n)]
    acc = {b: 0.0 for b in bands}
    total = 0.0
    frames = 0
    for start in range(0, max(1, len(use) - n), n):
        spec = fft([use[start + i] * window[i] for i in range(n)])
        for k in range(1, n // 2):
            power = abs(spec[k]) ** 2
            freq = k * sr / n
            total += power
            for lo, hi in bands:
                if lo <= freq < hi:
                    acc[(lo, hi)] += power
                    break
        frames += 1

    shares = {b: (100.0 * acc[b] / total if total else 0.0) for b in bands}
    return rms_db, clipped, shares, frames


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("files", nargs="+")
    ap.add_argument("-N", type=int, default=1024, help="FFT size (power of two, default 1024)")
    ap.add_argument("-s", type=float, default=1.2, help="seconds analysed per file (default 1.2)")
    ap.add_argument("--band", action="append", default=None,
                    help="band as LO-HI in Hz, repeatable (default 0-300 300-1000 1000-3000 3000-8000 8000-16000)")
    ap.add_argument("--channel", type=int, default=0, help="channel to analyse (default 0)")
    args = ap.parse_args(argv)

    bands = DEFAULT_BANDS
    if args.band:
        bands = []
        for spec in args.band:
            lo, hi = spec.split("-")
            bands.append((int(lo), int(hi)))

    header = f"{'file':<28}{'rms dBFS':>10}{'clip %':>9}   " + "  ".join(f"{lo}-{hi}" for lo, hi in bands)
    print(header)
    rc = 0
    for path in args.files:
        try:
            rms_db, clipped, shares, frames = report(path, bands, args.N, args.s, args.channel)
        except Exception as exc:  # noqa: BLE001 - CLI reporting
            print(f"{os.path.basename(path):<28}  ERROR: {exc}")
            rc = 1
            continue
        cells = "  ".join(f"{shares[b]:6.1f}%" for b in bands)
        print(f"{os.path.basename(path):<28}{rms_db:10.1f}{clipped:8.2f}%   {cells}   (n={frames})")
    return rc


if __name__ == "__main__":
    sys.exit(main())

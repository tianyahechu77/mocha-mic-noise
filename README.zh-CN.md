# 小米平板1（mocha）麦克风底噪排查 + 可用的 ALSA 控件工具

**结论先说**：这台 2014 年的平板上，codec 自带的 DSP 降噪**不管用**。
实测那颗标着 `FFP+NS` 的固件程序只做了约 3 dB 的整体衰减，对 3–8 kHz 的嘶声
没有任何选择性抑制；嘶声来自麦克风/模拟前端（比 codec 自身底噪高约 30 dB），
就是十年电解电容老化麦的正常表现。

顺带两个更有普适价值的东西：

* [`tools/mixctl`](tools/mixctl)：约 300 行 Go，直接对 `SNDRV_CTL_*` 发 ioctl。
  这台机器的 `tinymix` 的 `set` 子命令是坏的（参数计数整体偏移 2，任何写法都报
  `Error: N values given, but control only takes M`），mixctl 绕开了它；同时记录了
  **这版 vendor 内核私有化的 ALSA 结构体尺寸**（按标准头写，读写一律 `ENOTTY`）。
* [`docs/03-pitfalls.md`](docs/03-pitfalls.md)：四个会让你误判"硬件坏了"的坑。

## 测试环境

| | |
|---|---|
| 设备 | 小米平板1（`mocha`），NVIDIA Tegra K1 |
| ROM | LineageOS 17.1（Android 10），内核 `3.10.108_Dargons10_V5.40` |
| Codec | Realtek **RT5671**，I²C `0-001c`，vendor 驱动带 `codec_reg`/`index_reg`/`dsp_reg` sysfs 节点 |
| 症状 | 每段录音都有很响的"沙沙"声（3–8 kHz 为主），人声发闷发远 |

## 实测数据

电平单位 dBFS，48 kHz/16-bit，A/D 增益寄存器 `0x1C = 0x2f`（出厂），
`DRC Pre Boost = 0`，每次录约 6 s，频段能量用 1024 点 Hann 窗 FFT。

### 1. 内置麦的全部 DSP 程序（`DSP Function Switch`）

| # | 程序 | RMS | 削波比例 | 3–8 kHz 占比 |
|---|---|---|---|---|
| 0 | `Disable` | 全 0 静音 | — | — |
| 1 | `BuiltinMic AEC-2mic` | −6.0 | 14.0 % | 62.6 % |
| 2 | `BuiltinMic ezAEC-2mic` | −3.5 | 32.3 % | 58.0 % |
| 3 | `BuiltinMic AEC-1mic` | −2.4 | 45.7 % | 49.7 % |
| 4 | `BuiltinMic ezAEC-1mic` | −2.0 | 51.2 % | 55.5 % |
| 5 | `BuiltinMic 48K-stereo+FFP+NS`（出厂值） | −9.4 | 1.9 % | 56.7 % |

出厂那项本来就是六个里最好的；AEC 系列反而高 7–12 dB 且削波 14–51 %。
`Disable` 时采集返回全 0 —— **DSP 是这条通路的必需环节，关不掉**。

### 2. 带 NS 的程序到底有没有降噪

同一通路同一增益，`DSP UL Mux` 在 `DSP`/`Bypass` 之间交替各录 4 s，交替 3 轮抵消环境漂移：

| 组 | DSP(FFP+NS) | Bypass | Δ 电平 | Δ(3–8 kHz 占比) |
|---|---|---|---|---|
| 1 | −49.8 | −46.5 | −3.4 dB | +19.3 pt |
| 2 | −51.5 | −49.1 | −2.5 dB | −11.4 pt |
| 3 | −51.6 | −47.3 | −4.3 dB | +7.4 pt |
| 中位数 | **−51.5** | **−47.3** | **−3.4 dB** | 无一致方向 |

⇒ 只是整体压低约 3 dB，没有频段选择性。**结论：codec DSP 降噪对这段嘶声无效。**

### 3. 底噪到底从哪来

| 采集输入 | RMS | 3–8 kHz 占比 |
|---|---|---|
| 空脚 `BST1`（不接任何麦克风） | **−55.0** | 23.7 % |
| 主麦 `BST2`，`IN2 Boost = 0` | −53.4 | 39.6 % |
| 主麦 `BST2`，`IN2 Boost = 3`（出厂） | **−25.5** | 59.6 % |

* codec+ADC 自身底噪只有 −55 dBFS，比麦克风通路低 30 dB；
* `IN2 Boost`（模拟 PGA，0–8）从 0 到 3 带来约 28 dB 增益，嘶声随之同幅上涨，
  **加大模拟增益不改善信噪比**；
* ⇒ 嘶声来自麦克风/模拟前端（老化驻极体），不在 codec，也不在数字域。

## 复现方法

采集步骤（路由怎么建、`tinycap_mocha` 的坑、为什么每次要 `killall audioserver`）见
[`docs/01-how-to-measure.md`](docs/01-how-to-measure.md)；频段分析脚本
[`tools/spectrum_report.py`](tools/spectrum_report.py)，纯标准库，不需要 numpy。

## 本仓库不含什么

**原始录音不上传**（里面是店里真实环境声和人声）。要复现，方法、工具、脚本和全部
数字都在这里。

## 许可

MIT，见 [LICENSE](LICENSE)。注意 `mixctl` 里的结构体尺寸是**这版 vendor 内核**的实测值，
不是上游 ALSA 的，换设备前先看它 README 里的说明。

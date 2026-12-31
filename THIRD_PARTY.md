# Work by others

tinywidget itself is under the Apache License 2.0, see [LICENSE](LICENSE). It
contains the work below. The texts of the other licences are in
[licenses](licenses).

| What | Where | From | Licence |
| --- | --- | --- | --- |
| Go fonts, converted to bitmaps | `paint/fonts` | Bigelow & Holmes | BSD 3-clause, `go-fonts.txt` |
| Icons, except Shift and ShiftLock, converted to bitmaps | `paint/icons`, `tools/genfont/icons` | Google's Material Icons | Apache 2.0, `LICENSE` |
| Display and DMA drivers, ported from C to Go | `backend/internal/dsi`, `st7701`, `ppa`, `qspi` and `axs15231b` | Espressif's ESP-IDF 5.5.1 and 5.5.2, and `esp_lcd_axs15231b` | Apache 2.0, `LICENSE` |
| The editor of the playground, bundled into one file | `playground/site/editor.js` | CodeMirror and Lezer | MIT, `codemirror.txt` |
| The flash tool of the playground, bundled into one file | `playground/site/esptool.js` | Espressif's esptool-js 0.8.0, with esp-flasher-stub, pako and atob-lite | Apache 2.0, `LICENSE`; the others MIT, `esptool.txt` |
| Voltage adjustment in a test program, ported from C to Go | `backend/jc4880/cmd/coreclock` | Espressif's ESP-IDF 5.5.1, `pmu_pvt.c` | Apache 2.0, `LICENSE` |
| The Guition panel's table of settings | `backend/internal/st7701` | Guition's edition of Espressif's `esp_lcd_st7701_mipi.c`, copyright 2023-2024 Espressif Systems (Shanghai) CO LTD | Apache 2.0, `LICENSE` |
| The Waveshare panels' tables of settings | `backend/internal/st7701` and `axs15231b` | Waveshare's `esp32_p4_wifi6_touch_lcd_4_3` and `ESP32-S3-Touch-LCD-3.5B` | Apache 2.0, `LICENSE` |
| Linker scripts, with small changes | `backend/jc4880/targets`, `backend/waveshare/targets`, `experiments/coexist/targets` | TinyGo 0.45.0 | BSD 3-clause, `tinygo.txt` |

A program made with tinywidget contains the fonts and the icons. On the board
it also contains the drivers, and what TinyGo itself puts in. Apps that you
hand out have to come with these notices.

Not part of this repository, but built into programs that use them:

- the PC window: Ebitengine (Apache 2.0) and what it depends on
- Wi-Fi on the board: `tiny_esp_hosted` (Apache 2.0) and lneto (BSD)
- Bluetooth on the board: `tiny_esp_hosted` (Apache 2.0), or TinyGo's espradio
  with Espressif's radio libraries (see there)

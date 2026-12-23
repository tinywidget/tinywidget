# Work by others

tinywidget itself is under the Apache License 2.0, see [LICENSE](LICENSE). It
contains the work below. The texts of the other licences are in
[licenses](licenses).

| What | Where | From | Licence |
| --- | --- | --- | --- |
| Go fonts, converted to bitmaps | `paint/fonts` | Bigelow & Holmes | BSD 3-clause, `go-fonts.txt` |
| Icons, except Shift and ShiftLock, converted to bitmaps | `paint/icons`, `tools/genfont/icons` | Google's Material Icons | Apache 2.0, `LICENSE` |
| Display and DMA drivers, ported from C to Go | `backend/jc4880/internal/dsi`, `st7701` and `ppa` | Espressif's ESP-IDF 5.5.1 | Apache 2.0, `LICENSE` |
| The panel's table of settings | `backend/jc4880/internal/st7701` | Guition's edition of Espressif's `esp_lcd_st7701_mipi.c`, copyright 2023-2024 Espressif Systems (Shanghai) CO LTD | Apache 2.0, `LICENSE` |
| Linker script, with a changed memory size | `backend/jc4880/targets`, `experiments/coexist/targets` | TinyGo 0.45.0 | BSD 3-clause, `tinygo.txt` |

A program made with tinywidget contains the fonts and the icons. On the board
it also contains the drivers, and what TinyGo itself puts in. Apps that you
hand out have to come with these notices.

Not part of this repository, but built into programs that use them:

- the PC window: Ebitengine (Apache 2.0) and what it depends on
- Wi-Fi on the board: `tiny_esp_hosted` (Apache 2.0) and lneto (BSD)

# Display and Wi-Fi at the same time

A list scrolls by itself while the ESP32-C6 scans for networks non-stop. It
needs `tiny_esp_hosted` and `tinygo_gui_playground` next to this repository.

    tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 .
    tinygo monitor -port /dev/ttyACM0

Result on the Guition JC4880P443C (P4 rev 1.3), TinyGo 0.45.0, 2026-12-23,
over 11 minutes:

| | |
| --- | --- |
| Frames drawn while scanning (after start-up) | 38441 of 38443 |
| Longest time to prepare a frame | 16.5 ms, of 16.4 ms available |
| Display underruns | 0 |
| Scans | 241, none failed |
| SDIO receive errors | 0 |
| Garbage collection pause | 1.2 ms display only, 2.6 ms with Wi-Fi |
| Heap after a collection | 108 to 114 KB of 181 KB, not growing |

- Starting the C6 costs one late frame, and so does drawing the first rows.
- Most of the heap is garbage from this program and the scans. A collection
  runs about once a minute.
- Not covered: being joined to a network, and moving data over it.

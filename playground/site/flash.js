// Puts a program on a board through the browser's Web Serial, and shows what
// the board prints.
import { ESPLoader, Transport } from "./esptool.js";
import { forFlash } from "./image.js";

export const canFlash = "serial" in navigator;

const baud = 115200; // changing it later reopens the port, which resets some boards
const wait = (ms) => new Promise((done) => setTimeout(done, ms));

// flash writes the program and starts it. say gets what is going on.
export async function flash(port, board, program, say) {
  const transport = new Transport(port);
  const quiet = { clean() {}, write() {}, writeLine() {} };
  try {
    const loader = new ESPLoader({ transport, baudrate: baud, terminal: quiet });
    say("Connecting…");
    try {
      await loader.main();
    } catch (e) {
      throw new Error("The board doesn't answer. Is another program using it? Or hold BOOT, tap RST, let go of BOOT and try again. (" + e.message + ")");
    }
    const chip = loader.chip.CHIP_NAME;
    if (chip !== board.chip) throw new Error(`This board has an ${chip}, but the ${board.title} has an ${board.chip}. Nothing was written.`);
    const found = await loader.detectFlashSize();
    const size = loader.chip.FLASH_SIZES[found];
    if (size === undefined) throw new Error("The size of its flash is unknown. Nothing was written.");
    await loader.writeFlash({
      fileArray: [{ data: await forFlash(program, size), address: board.offset }],
      flashMode: "keep", flashFreq: "keep", flashSize: "keep", eraseAll: false,
      compress: !loader.usesUsbJtagSerial(), // doesn't always work over the chip's own USB
      reportProgress: (_, written, total) => say(`Flashing, ${Math.floor(100 * written / total)} %`),
    });
    await loader.after("hard_reset");
  } finally {
    await transport.disconnect().catch(() => {});
  }
}

// listen hands on what the board prints, until the returned function is called.
export function listen(port, print) {
  let reader, stopped = false;
  const same = (a) => {
    const x = a.getInfo(), y = port.getInfo();
    return x.usbVendorId === y.usbVendorId && x.usbProductId === y.usbProductId;
  };
  const done = (async () => {
    // A board with USB of its own goes away and comes back when it starts.
    for (let tries = 0; tries < 20 && !stopped; tries++) {
      for (const p of new Set([port, ...(await navigator.serial.getPorts()).filter(same)])) {
        try {
          await p.open({ baudRate: baud });
        } catch { continue; }
        try {
          await p.setSignals({ dataTerminalReady: false, requestToSend: false }).catch(() => {});
          const text = new TextDecoder();
          let line = "";
          reader = p.readable.getReader();
          while (!stopped) {
            const { value, done } = await reader.read();
            if (done) break;
            tries = 0;
            const lines = (line + text.decode(value, { stream: true })).split(/\r?\n/);
            line = lines.pop().slice(-2000);
            lines.forEach(print);
          }
        } catch { // unplugged, or started again
        } finally {
          reader?.releaseLock();
          reader = undefined;
          await p.close().catch(() => {});
        }
        if (stopped) return;
      }
      await wait(500);
    }
  })();
  return async () => {
    stopped = true;
    await reader?.cancel().catch(() => {});
    await done;
  };
}

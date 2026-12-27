// What the boards' boot code wants to know is in the first bytes of a program.

// forFlash returns the program with the size of the flash chip in it, as
// TinyGo's own flash tool does. size is Espressif's number for it, such as 0x20
// for 4 MB. (esptool-js 0.8.0 can do this too, but then gets the hash wrong.)
export async function forFlash(program, size) {
  if (program.length < 24 || program[0] !== 0xe9) throw new Error("This isn't a program for an ESP32.");
  const image = program.slice();
  image[3] = image[3] & 0x0f | size;
  if (image[23] & 1) { // a SHA-256 follows
    const end = hashedPart(image);
    if (end + 32 > image.length) throw new Error("The program isn't complete.");
    image.set(new Uint8Array(await crypto.subtle.digest("SHA-256", image.subarray(0, end))), end);
  }
  return image;
}

// hashedPart is the size of the header, the segments and the checksum, which
// is the last byte of a block of 16.
function hashedPart(image) {
  const view = new DataView(image.buffer, image.byteOffset, image.byteLength);
  let at = 24;
  for (let n = image[1]; n > 0; n--) {
    if (at + 8 > image.length) throw new Error("The program isn't complete.");
    at += 8 + view.getUint32(at + 4, true);
  }
  return (at & ~15) + 16;
}

package dsi

// DSI packet data types (MIPI DSI spec, also mipi_dsi_types.h).
const (
	dtDCSShortWrite0 = 0x05 // command, no parameter
	dtDCSShortWrite1 = 0x15 // command plus one parameter byte
	dtDCSRead0       = 0x06 // read with no parameter
	dtSetMaxReturn   = 0x37 // tell the panel how many bytes to send back
	dtDCSLongWrite   = 0x39 // command plus any number of parameters
)

// maxPayload bounds a long write. The ST7701 table's longest is 16 bytes of
// parameters; 64 leaves room without letting the word buffer grow.
const maxPayload = 64

// header packs a packet header the way GEN_HDR wants it:
// bits 23:16 = second byte, 15:8 = first byte, 7:6 = virtual channel,
// 5:0 = data type.
func header(vc uint8, dt uint8, lsb, msb byte) uint32 {
	return uint32(msb)<<16 | uint32(lsb)<<8 | uint32(vc&3)<<6 | uint32(dt&0x3F)
}

// encodeDCSWrite turns a DCS command and its parameters into what the host
// wants: payload words for GEN_PLD_DATA (long writes only) and one header
// word for GEN_HDR, written last because the header write sends the packet.
//
// It ports mipi_dsi_hal_host_gen_write_dcs_command with 8-bit commands:
//   - no parameters: short write 0, the command in the header
//   - one parameter: short write 1, command and parameter in the header
//   - more:          long write, command and parameters packed little-endian
//     into 32-bit words, and the byte count in the header
//
// words must hold (1+len(params)+3)/4 entries. It returns the header and how
// many words it filled. Writing into the caller's buffer, rather than
// returning a new slice, keeps TinyGo from allocating on every command.
func encodeDCSWrite(vc uint8, cmd byte, params []byte, words []uint32) (hdr uint32, n int) {
	switch len(params) {
	case 0:
		return header(vc, dtDCSShortWrite0, cmd, 0), 0
	case 1:
		return header(vc, dtDCSShortWrite1, cmd, params[0]), 0
	}
	size := 1 + len(params)
	for i := 0; i < size; i++ {
		b := cmd
		if i > 0 {
			b = params[i-1]
		}
		if i%4 == 0 {
			words[n] = 0
			n++
		}
		words[n-1] |= uint32(b) << (8 * (i % 4))
	}
	return header(vc, dtDCSLongWrite, byte(size), byte(size>>8)), n
}

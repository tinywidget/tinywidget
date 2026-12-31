package ble

// sbox is AES's table of substitutions.
var sbox [256]uint8

func init() {
	// p goes through all numbers but 0 by multiplying with 3, and q through
	// their inverses by dividing by it.
	p, q := uint8(1), uint8(1)
	for {
		p ^= double(p)
		q ^= q << 1
		q ^= q << 2
		q ^= q << 4
		if q&0x80 != 0 {
			q ^= 0x09
		}
		sbox[p] = q ^ (q<<1 | q>>7) ^ (q<<2 | q>>6) ^ (q<<3 | q>>5) ^ (q<<4 | q>>4) ^ 0x63
		if p == 1 {
			break
		}
	}
	sbox[0] = 0x63
}

func double(b uint8) uint8 { return b<<1 ^ b>>7*0x1B }

// encrypt is AES-128 for one block. Go's crypto/aes would bring the self-tests
// of all of its cryptography along, which is a lot of flash and runs at every
// start.
func encrypt(k, in key) (s key) {
	s = xor(in, k)
	rcon := uint8(1)
	for round := range 10 {
		// Substitute, and turn row r by r columns.
		var t key
		for i := range t {
			t[i] = sbox[s[(i+i%4*4)%16]]
		}
		if round < 9 { // mix each column
			for c := 0; c < 16; c += 4 {
				a := [4]uint8(t[c:])
				all := a[0] ^ a[1] ^ a[2] ^ a[3]
				for r := range a {
					t[c+r] = a[r] ^ all ^ double(a[r]^a[(r+1)%4])
				}
			}
		}
		// The next key.
		k[0] ^= sbox[k[13]] ^ rcon
		k[1] ^= sbox[k[14]]
		k[2] ^= sbox[k[15]]
		k[3] ^= sbox[k[12]]
		for i := 4; i < 16; i++ {
			k[i] ^= k[i-4]
		}
		rcon = double(rcon)
		s = xor(t, k)
	}
	return s
}

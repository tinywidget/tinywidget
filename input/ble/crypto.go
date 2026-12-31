package ble

import (
	"encoding/binary"
)

// The functions of the Security Manager, with the names they have in the
// Bluetooth Core Specification, Vol 3, Part H. All numbers have their highest
// byte first here; on the air it is the other way round.

type key = [16]byte

func xor(a, b key) key {
	for i := range a {
		a[i] ^= b[i]
	}
	return a
}

// cmac is AES-CMAC, RFC 4493.
func cmac(k key, m []byte) key {
	double := func(v key) key {
		top := v[0] >> 7
		for i := range 15 {
			v[i] = v[i]<<1 | v[i+1]>>7
		}
		v[15] = v[15]<<1 ^ top*0x87
		return v
	}
	sub := double(encrypt(k, key{}))
	var x, last key
	for len(m) > 16 {
		x = encrypt(k, xor(x, key(m[:16])))
		m = m[16:]
	}
	n := copy(last[:], m)
	if n < 16 {
		last[n] = 0x80
		sub = double(sub)
	}
	return encrypt(k, xor(x, xor(last, sub)))
}

// address is a device's address with its type (0 public, 1 random) first.
type address [7]byte

// c1 confirms a random number in legacy pairing.
func c1(k, r key, preq, pres [7]byte, ia, ra address) key {
	var p1, p2 key
	copy(p1[0:], pres[:])
	copy(p1[7:], preq[:])
	p1[14], p1[15] = ra[0], ia[0]
	copy(p2[4:], ia[1:])
	copy(p2[10:], ra[1:])
	return encrypt(k, xor(encrypt(k, xor(r, p1)), p2))
}

// s1 makes the short-term key in legacy pairing.
func s1(k, r1, r2 key) key {
	var r key
	copy(r[:8], r1[8:])
	copy(r[8:], r2[8:])
	return encrypt(k, r)
}

// f4 confirms a random number in LE Secure Connections.
func f4(u, v [32]byte, x key, z byte) key {
	m := make([]byte, 0, 65)
	m = append(append(append(m, u[:]...), v[:]...), z)
	return cmac(x, m)
}

// f5 makes the key for f6 and the long-term key.
func f5(w [32]byte, n1, n2 key, a1, a2 address) (mac, ltk key) {
	t := cmac(key{0x6C, 0x88, 0x83, 0x91, 0xAA, 0xF5, 0xA5, 0x38, 0x60, 0x37, 0x0B, 0xDB, 0x5A, 0x60, 0x83, 0xBE}, w[:])
	m := append(make([]byte, 0, 53), 0, 'b', 't', 'l', 'e')
	m = append(append(append(append(m, n1[:]...), n2[:]...), a1[:]...), a2[:]...)
	m = append(m, 1, 0) // the length, 256
	mac = cmac(t, m)
	m[0] = 1
	return mac, cmac(t, m)
}

// f6 checks that both sides have the same key.
func f6(w, n1, n2, r key, io [3]byte, a1, a2 address) key {
	m := make([]byte, 0, 65)
	m = append(append(append(append(append(append(m, n1[:]...), n2[:]...), r[:]...), io[:]...), a1[:]...), a2[:]...)
	return cmac(w, m)
}

// resolves reports whether a random address belongs to the device with this
// identity key.
func resolves(irk key, a address) bool {
	if a[0] != 1 || a[1]>>6 != 1 {
		return false
	}
	h := encrypt(irk, key{13: a[1], 14: a[2], 15: a[3]})
	return h[13] == a[4] && h[14] == a[5] && h[15] == a[6]
}

func passkeyBytes(p uint32) (k key) {
	binary.BigEndian.PutUint32(k[12:], p)
	return k
}

// reversed copies b back to front.
func reversed(to, b []byte) {
	for i := range b {
		to[len(b)-1-i] = b[i]
	}
}

func flipKey(b []byte) (k key) { reversed(k[:], b[:16]); return k }

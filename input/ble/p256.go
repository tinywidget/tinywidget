package ble

import "math/bits"

// The curve P-256, only as far as pairing needs it. Go's own crypto/ecdh works
// with TinyGo too, but keeps a table of 88 KB in memory.

// felem is a number modulo the prime p of P-256, times 2^256 (Montgomery's
// form), lowest word first.
type felem [8]uint32

var (
	prime = felem{0xFFFFFFFF, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0, 0, 1, 0xFFFFFFFF}
	// 2^512 mod p, to get into Montgomery's form
	rr = felem{0x00000003, 0x00000000, 0xFFFFFFFF, 0xFFFFFFFB, 0xFFFFFFFE, 0xFFFFFFFF, 0xFFFFFFFD, 0x00000004}

	curveB, one felem
	base        point
	order       = [8]uint32{0xFC632551, 0xF3B9CAC2, 0xA7179E84, 0xBCE6FAAD, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0xFFFFFFFF}
)

func init() {
	one = felem{1}
	one.mul(&one, &rr)
	from := func(w felem) (f felem) { f.mul(&w, &rr); return f }
	curveB = from(felem{0x27D2604B, 0x3BCE3C3E, 0xCC53B0F6, 0x651D06B0, 0x769886BC, 0xB3EBBD55, 0xAA3A93E7, 0x5AC635D8})
	base = point{
		from(felem{0xD898C296, 0xF4A13945, 0x2DEB33A0, 0x77037D81, 0x63A440F2, 0xF8BCE6E5, 0xE12C4247, 0x6B17D1F2}),
		from(felem{0x37BF51F5, 0xCBB64068, 0x6B315ECE, 0x2BCE3357, 0x7C0F9E16, 0x8EE7EB4A, 0xFE1A7F9B, 0x4FE342E2}),
		one,
	}
}

// reduce subtracts p if f and the carry above it are at least p, without a
// branch that depends on the numbers.
func (f *felem) reduce(carry uint32) {
	var t felem
	var borrow uint32
	for i := range t {
		t[i], borrow = bits.Sub32(f[i], prime[i], borrow)
	}
	_, borrow = bits.Sub32(carry, 0, borrow)
	mask := -borrow // all ones if f was less than p
	for i := range f {
		f[i] = f[i]&mask | t[i]&^mask
	}
}

func (f *felem) add(a, b *felem) {
	var c uint32
	for i := range f {
		f[i], c = bits.Add32(a[i], b[i], c)
	}
	f.reduce(c)
}

func (f *felem) sub(a, b *felem) {
	var c uint32
	for i := range f {
		f[i], c = bits.Sub32(a[i], b[i], c)
	}
	mask := -c
	c = 0
	for i := range f {
		f[i], c = bits.Add32(f[i], prime[i]&mask, c)
	}
}

// mul sets f to a*b/2^256.
func (f *felem) mul(a, b *felem) {
	var t [10]uint32
	for i := range 8 {
		var c uint64
		for j := range 8 {
			c += uint64(a[i])*uint64(b[j]) + uint64(t[j])
			t[j] = uint32(c)
			c >>= 32
		}
		c += uint64(t[8])
		t[8], t[9] = uint32(c), uint32(c>>32)

		m := uint64(t[0]) // p's lowest word is -1, so this makes t[0] zero
		c = (m*uint64(prime[0]) + uint64(t[0])) >> 32
		for j := 1; j < 8; j++ {
			c += m*uint64(prime[j]) + uint64(t[j])
			t[j-1] = uint32(c)
			c >>= 32
		}
		c += uint64(t[8])
		t[7] = uint32(c)
		t[8] = t[9] + uint32(c>>32)
	}
	copy(f[:], t[:8])
	f.reduce(t[8])
}

// invert sets f to 1/a, which is a^(p-2).
func (f *felem) invert(a *felem) {
	e := prime
	e[0] -= 2
	r := one
	for i := 255; i >= 0; i-- {
		r.mul(&r, &r)
		if e[i/32]>>(i%32)&1 != 0 { // the same for every a
			r.mul(&r, a)
		}
	}
	*f = r
}

// fromBytes reads 32 bytes, the highest first. ok is false if they are p or more.
func (f *felem) fromBytes(b []byte) (ok bool) {
	w := words(b)
	var borrow uint32
	for i := range w {
		_, borrow = bits.Sub32(w[i], prime[i], borrow)
	}
	v := felem(w)
	f.mul(&v, &rr)
	return borrow != 0
}

func words(b []byte) (w [8]uint32) {
	for i := range 32 {
		w[i/4] |= uint32(b[31-i]) << (8 * (i % 4))
	}
	return w
}

func (f *felem) bytes(b []byte) {
	v := felem{1}
	v.mul(f, &v)
	for i := range 32 {
		b[31-i] = byte(v[i/4] >> (8 * (i % 4)))
	}
}

// point is x/z, y/z.
type point struct{ x, y, z felem }

// add sets p to a+b for any two points, also the same one twice. It is
// algorithm 4 of Renes, Costello and Batina, "Complete addition formulas for
// prime order elliptic curves".
func (p *point) add(a, b *point) {
	var t0, t1, t2, t3, t4, x, y, z felem
	t0.mul(&a.x, &b.x)
	t1.mul(&a.y, &b.y)
	t2.mul(&a.z, &b.z)
	t3.add(&a.x, &a.y)
	t4.add(&b.x, &b.y)
	t3.mul(&t3, &t4)
	t4.add(&t0, &t1)
	t3.sub(&t3, &t4)
	t4.add(&a.y, &a.z)
	x.add(&b.y, &b.z)
	t4.mul(&t4, &x)
	x.add(&t1, &t2)
	t4.sub(&t4, &x)
	x.add(&a.x, &a.z)
	y.add(&b.x, &b.z)
	x.mul(&x, &y)
	y.add(&t0, &t2)
	y.sub(&x, &y)
	z.mul(&curveB, &t2)
	x.sub(&y, &z)
	z.add(&x, &x)
	x.add(&x, &z)
	z.sub(&t1, &x)
	x.add(&t1, &x)
	y.mul(&curveB, &y)
	t1.add(&t2, &t2)
	t2.add(&t1, &t2)
	y.sub(&y, &t2)
	y.sub(&y, &t0)
	t1.add(&y, &y)
	y.add(&t1, &y)
	t1.add(&t0, &t0)
	t0.add(&t1, &t0)
	t0.sub(&t0, &t2)
	t1.mul(&t4, &y)
	t2.mul(&t0, &y)
	y.mul(&x, &z)
	y.add(&y, &t2)
	x.mul(&t3, &x)
	x.sub(&x, &t1)
	z.mul(&t4, &z)
	t1.mul(&t3, &t0)
	z.add(&z, &t1)
	p.x, p.y, p.z = x, y, z
}

// mul sets p to k*q. It takes the same steps for every k. pause is called now
// and then, to let other goroutines run.
func (p *point) mul(k [8]uint32, q *point, pause func()) {
	r := [2]point{{y: one}, *q} // the second is always q more than the first
	for i := 255; i >= 0; i-- {
		bit := k[i/32] >> (i % 32) & 1
		swap(&r[0], &r[1], bit)
		r[1].add(&r[0], &r[1])
		r[0].add(&r[0], &r[0])
		swap(&r[0], &r[1], bit)
		if i%32 == 0 && pause != nil {
			pause()
		}
	}
	*p = r[0]
}

func swap(a, b *point, yes uint32) {
	mask := -yes
	for _, f := range [3][2]*felem{{&a.x, &b.x}, {&a.y, &b.y}, {&a.z, &b.z}} {
		for i := range f[0] {
			t := (f[0][i] ^ f[1][i]) & mask
			f[0][i] ^= t
			f[1][i] ^= t
		}
	}
}

// onCurve reports whether y² = x³ - 3x + b, for a point whose z is 1.
func (p *point) onCurve() bool {
	var l, r, t felem
	l.mul(&p.y, &p.y)
	r.mul(&p.x, &p.x)
	r.mul(&r, &p.x)
	t.add(&p.x, &p.x)
	t.add(&t, &p.x)
	r.sub(&r, &t)
	r.add(&r, &curveB)
	return l == r
}

// goodKey reports whether k can be a private key: from 1 to the order less 1.
func goodKey(k [8]uint32) bool {
	var borrow, any uint32
	for i := range k {
		_, borrow = bits.Sub32(k[i], order[i], borrow)
		any |= k[i]
	}
	return borrow != 0 && any != 0
}

// multiply returns k*q as x and y, 32 bytes each, the highest first.
func multiply(k [8]uint32, q *point, pause func()) (out [64]byte) {
	var p point
	p.mul(k, q, pause)
	var i felem
	i.invert(&p.z)
	p.x.mul(&p.x, &i)
	p.y.mul(&p.y, &i)
	p.x.bytes(out[:32])
	p.y.bytes(out[32:])
	return out
}

// publicKey returns the public key for a private one, or false if that can't be
// one.
func publicKey(private [32]byte, pause func()) (key [64]byte, ok bool) {
	k := words(private[:])
	if !goodKey(k) {
		return key, false
	}
	return multiply(k, &base, pause), true
}

// sharedKey returns the x of private times the other side's public key. ok is
// false if that isn't a point on the curve, which could give the private key
// away.
func sharedKey(private [32]byte, public [64]byte, pause func()) (key [32]byte, ok bool) {
	q := point{z: one}
	if !q.x.fromBytes(public[:32]) || !q.y.fromBytes(public[32:]) || !q.onCurve() {
		return key, false
	}
	k := multiply(words(private[:]), &q, pause)
	copy(key[:], k[:])
	return key, true
}

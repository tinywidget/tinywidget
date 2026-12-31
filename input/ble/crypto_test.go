package ble

import (
	"bytes"
	"crypto/aes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func un(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func check(t *testing.T, what string, got []byte, want string) {
	t.Helper()
	if hex.EncodeToString(got) != want {
		t.Errorf("%s is %x, not %s", what, got, want)
	}
}

// The numbers are from RFC 4493 and from the Core Specification, Vol 3, Part H.
func TestCrypto(t *testing.T) {
	k := key(un("2b7e151628aed2a6abf7158809cf4f3c"))
	m := un("6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411")
	for n, want := range map[int]string{0: "bb1d6929e95937287fa37d129b756746", 16: "070a16b46b4d4144f79bdd9dd04a287c", 40: "dfa66747de9ae63030ca32611497c827"} {
		c := cmac(k, m[:n])
		check(t, "cmac", c[:], want)
	}
	c := c1(key{}, key(un("5783d52156ad6f0e6388274ec6702ee0")), [7]byte(un("07071000000101")), [7]byte(un("05000800000302")),
		address(un("01a1a2a3a4a5a6")), address(un("00b1b2b3b4b5b6")))
	check(t, "c1", c[:], "1e1e3fef878988ead2a74dc5bef13b86")
	c = s1(key{}, key(un("000f0e0d0c0b0a091122334455667788")), key(un("010203040506070899aabbccddeeff00")))
	check(t, "s1", c[:], "9a1fe1f0e8b0f49b5b4216ae796da062")

	u := [32]byte(un("20b003d2f297be2c5e2c83a7e9f9a5b9eff49111acf4fddbcc0301480e359de6"))
	v := [32]byte(un("55188b3d32f6bb9a900afcfbeed4e72a59cb9ac2f19d7cfb6b4fdd49f47fc5fd"))
	n1, n2 := key(un("d5cb8454d177733effffb2ec712baeab")), key(un("a6e8e7cc25a75f6e216583f7ff3dc4cf"))
	a1, a2 := address(un("00561237371fce")), address(un("00a713702dcfc1"))
	a1 = address(un("0056123737bfce"))
	c = f4(u, v, n1, 0)
	check(t, "f4", c[:], "f2c916f107a9bd1cf1eda1bea974872d")
	mac, ltk := f5([32]byte(un("ec0234a357c8ad05341010a60a397d9b99796b13b4f866f1868d34f373bfa698")), n1, n2, a1, a2)
	check(t, "f5's first", mac[:], "2965f176a1084a02fd3f6a20ce636e20")
	check(t, "f5's second", ltk[:], "6986791169d7cd23980522b594750a38")
	c = f6(mac, n1, n2, key(un("12a3343bb453bb5408da42d20c2d0fc8")), [3]byte{1, 1, 2}, a1, a2)
	check(t, "f6", c[:], "e3c473989cd0e8c5d26c0b09da958f61")
	irk := key(un("ec0234a357c8ad05341010a60a397d9b"))
	if !resolves(irk, address(un("017081940dfbaa"))) || resolves(irk, address(un("017081940dfbab"))) || resolves(irk, address(un("007081940dfbaa"))) {
		t.Error("resolving an address")
	}
}

func TestDebugKeys(t *testing.T) {
	a := [32]byte(un("3f49f6d4a3c55f3874c9b3e3d2103f504aff607beb40b7995899b8a6cd3c1abd"))
	b := [32]byte(un("55188b3d32f6bb9a900afcfbeed4e72a59cb9ac2f19d7cfb6b4fdd49f47fc5fd"))
	pa, _ := publicKey(a, nil)
	pb, _ := publicKey(b, nil)
	check(t, "public A", pa[:32], "20b003d2f297be2c5e2c83a7e9f9a5b9eff49111acf4fddbcc0301480e359de6")
	s, ok := sharedKey(a, pb, nil)
	check(t, "shared", s[:], "ec0234a357c8ad05341010a60a397d9b99796b13b4f866f1868d34f373bfa698")
	if !ok {
		t.Error("refused")
	}
}

func TestAgainstGo(t *testing.T) {
	for range 100 {
		k, _ := ecdh.P256().GenerateKey(rand.Reader)
		o, _ := ecdh.P256().GenerateKey(rand.Reader)
		pub, ok := publicKey([32]byte(k.Bytes()), nil)
		if !ok || !bytes.Equal(pub[:], k.PublicKey().Bytes()[1:]) {
			t.Fatal("public key")
		}
		want, _ := k.ECDH(o.PublicKey())
		got, ok := sharedKey([32]byte(k.Bytes()), [64]byte(o.PublicKey().Bytes()[1:]), nil)
		if !ok || !bytes.Equal(got[:], want) {
			t.Fatal("shared key")
		}
	}
	// Points that aren't on the curve, and numbers that can't be keys.
	pub, _ := publicKey([32]byte{31: 7}, nil)
	pub[63] ^= 1
	if _, ok := sharedKey([32]byte{31: 7}, pub, nil); ok {
		t.Error("took a point that isn't on the curve")
	}
	if _, ok := sharedKey([32]byte{31: 7}, [64]byte{}, nil); ok {
		t.Error("took 0, 0")
	}
	if _, ok := sharedKey([32]byte{31: 7}, [64]byte(bytes.Repeat([]byte{255}, 64)), nil); ok {
		t.Error("took a number above the prime")
	}
	if _, ok := publicKey([32]byte{}, nil); ok {
		t.Error("took key 0")
	}
	if _, ok := publicKey([32]byte(un("ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551")), nil); ok {
		t.Error("took the order as a key")
	}
}

func BenchmarkShared(b *testing.B) {
	pub, _ := publicKey([32]byte{31: 7}, nil)
	for b.Loop() {
		sharedKey([32]byte{5, 31: 9}, pub, nil)
	}
}

func TestAES(t *testing.T) {
	for range 10000 {
		var k, in, want key
		rand.Read(k[:])
		rand.Read(in[:])
		c, err := aes.NewCipher(k[:])
		if err != nil {
			t.Fatal(err)
		}
		c.Encrypt(want[:], in[:])
		if got := encrypt(k, in); got != want {
			t.Fatalf("key %x, block %x: got %x, want %x", k, in, got, want)
		}
	}
}

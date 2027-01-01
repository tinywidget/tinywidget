package audio

import (
	"encoding/hex"
	"slices"
	"testing"
)

func TestButtons(t *testing.T) {
	for _, c := range []struct {
		name, descriptor string
		reports          []string
		want             []Button
	}{
		{"a bit for each", "050c0901a101" + "15002501" + "09e909ea09e2" + "75019503" + "8102" + "9505" + "8101" + "c0",
			[]string{"01", "00", "02", "04", "08"}, []Button{Louder, 0, Softer, Mute, 0}},
		{"with a number, as a list", "050c0901a101" + "8503" + "1500" + "26ff03" + "1900" + "2aff03" + "7510" + "9501" + "8100" + "c0",
			[]string{"03e900", "030000", "04e900", "03cd00", "03"}, []Button{Louder, 0, 0, PlayStop, 0}},
	} {
		d, err := hex.DecodeString(c.descriptor)
		if err != nil {
			t.Fatal(err)
		}
		list := parseHID(d)
		for i, r := range c.reports {
			b, _ := hex.DecodeString(r)
			if got := pressed(list, b); got != c.want[i] {
				t.Errorf("%s: %s gives %#x, want %#x", c.name, r, got, c.want[i])
			}
		}
		for n := range d {
			parseHID(d[:n])
			e := slices.Clone(d)
			e[n] ^= 0x5A
			pressed(parseHID(e), []byte{1, 2, 3})
		}
	}
}

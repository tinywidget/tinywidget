package tinywidget_test

import (
	"math/rand"
	"strings"
	"testing"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

type form struct {
	*tester
	a, b *tw.TextField
	last string
}

func startForm(t *testing.T) *form {
	f := &form{a: &tw.TextField{Label: "First"}, b: &tw.TextField{Label: "Second", ObscureText: true, MaxLength: 5}}
	f.b.OnSubmitted = func(s string) { f.last = s }
	f.tester = start(t, 480, 800, &tw.Scaffold{Body: &tw.SingleChildScrollView{Child: &tw.Column{
		CrossAxisAlignment: tw.CrossAxisStretch,
		Children:           []tw.Widget{&tw.SizedBox{Height: 20}, f.a, &tw.SizedBox{Height: 600}, f.b, &tw.SizedBox{Height: 100}},
	}}})
	return f
}

func (f *form) tap(x, y int) { f.finger(x, y, true); f.finger(x, y, false) }

// key taps a key, on the page that is up.
func (f *form) key(r rune) {
	f.Helper()
	x, y, ok := f.app.FindKey(r)
	if !ok {
		f.Fatalf("no key %q on this page", r)
	}
	f.tap(x, y)
}

func (f *form) wait(steps int) {
	for range steps {
		f.step()
	}
}

func (f *form) open(field *tw.TextField) {
	field.Focus()
	f.wait(80)
}

func TestTypeEveryCharacter(t *testing.T)      { typeAll(t, tw.KeyboardText) }
func TestTypeEveryCharacterEmail(t *testing.T) { typeAll(t, tw.KeyboardEmail) }

func TestTypeEveryCharacterURL(t *testing.T) { typeAll(t, tw.KeyboardURL) }

func typeAll(t *testing.T, kind tw.KeyboardType) {
	f := startForm(t)
	f.a.KeyboardType = kind
	f.tap(100, 60) // on the field, which brings up the keyboard
	f.wait(30)
	want := ""
	for r := ' '; r <= '~'; r++ {
		want += string(r)
		found := false
		for _, turn := range []rune{0, tw.ShiftKey, tw.PageKey, tw.MoreKey} {
			if _, _, found = f.app.FindKey(r); found {
				break
			}
			if turn == 0 {
				if _, _, ok := f.app.FindKey(tw.ShiftKey); !ok {
					f.key(tw.PageKey) // back to letters
				}
				continue
			}
			f.key(turn)
			f.wait(40) // so that two shifts aren't a double tap
		}
		if _, _, ok := f.app.FindKey(r); !ok {
			t.Fatalf("%q can't be typed", r)
		}
		f.key(r)
	}
	if got := f.a.Controller.Text(); got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}

func TestKeyboardKeys(t *testing.T) {
	f := startForm(t)
	f.open(f.a)
	text := func(want string) {
		t.Helper()
		if got := f.a.Controller.Text(); got != want {
			t.Errorf("the text is %q, want %q", got, want)
		}
	}
	f.key(tw.ShiftKey)
	f.key('A')
	f.key('b') // shift is over after one letter
	f.key(tw.ShiftKey)
	f.key(tw.ShiftKey) // twice: stays on
	f.key('C')
	f.key('D')
	f.key(tw.ShiftKey)
	f.key('e')
	text("AbCDe")

	// The second finger lands before the first one lifts.
	x1, y1, _ := f.app.FindKey('q')
	x2, y2, _ := f.app.FindKey('p')
	f.finger(x1, y1, true)
	f.finger(x2, y2, true)
	f.finger(x2, y2, false)
	text("AbCDeqp")

	// Sliding to the next key corrects a miss.
	x2, _, _ = f.app.FindKey('w')
	for x := x1; x <= x2; x += 8 {
		f.finger(x, y1, true)
	}
	f.finger(x2, y1, false)
	text("AbCDeqpw")

	x, y, _ := f.app.FindKey(tw.DeleteKey)
	f.tap(x, y)
	text("AbCDeqp")
	f.s.X, f.s.Y, f.s.Down = x, y, true // held: 1, and more after 400 ms
	f.wait(20)
	text("AbCDeq")
	f.wait(14)
	if got := f.a.Controller.Text(); len(got) > 4 || len(got) < 2 {
		t.Errorf("holding Backspace left %q", got)
	}
	f.wait(100)
	text("")
	f.finger(x, y, false)

	f.key(tw.HideKey)
	f.wait(30)
	f.app.Type("x")
	text("")
}

// The keys go back to normal in a field for something else.
func TestKeyboardType(t *testing.T) {
	f := startForm(t)
	f.a.KeyboardType = tw.KeyboardEmail
	has := func(keys string, want bool) {
		t.Helper()
		for _, r := range keys {
			if _, _, ok := f.app.FindKey(r); ok != want {
				t.Errorf("key %q there: %v", r, ok)
			}
		}
	}
	f.open(f.a)
	has("@_- .", true)
	for _, r := range "a_b-c@d.e" {
		f.key(r)
	}
	if got := f.a.Controller.Text(); got != "a_b-c@d.e" {
		t.Errorf("typed %q", got)
	}
	f.b.KeyboardType = tw.KeyboardURL
	f.open(f.b)
	has("@_", false)
	has("/:- .", true)
	f.b.KeyboardType = tw.KeyboardText
	f.open(f.a)
	f.open(f.b)
	has("@_-/:", false)
	has(", .", true)

	f.a.KeyboardType, f.a.TextCapitalization = tw.KeyboardNumber, tw.CapitalizeWords
	f.a.Controller.SetText("")
	f.open(f.a)
	has("abAB @", false)
	for _, r := range "-1234567890.,5" {
		f.key(r)
	}
	f.key(tw.DeleteKey)
	if got := f.a.Controller.Text(); got != "-1234567890.," {
		t.Errorf("typed %q", got)
	}
	f.key(tw.HideKey)
	f.wait(30)
	f.open(f.b)
	has("ab", true)
}

func TestCapitalizationRules(t *testing.T) {
	for _, c := range []struct {
		before          string
		sentence, words bool
	}{
		{"", true, true}, {"  ", true, true}, {"\"", true, true}, {"a", false, false},
		{"One", false, false}, {"One ", false, true}, {"One. ", true, true}, {"One.", false, false},
		{"Really?! ", true, true}, {"Well… ", true, true}, {"Well... ", true, true}, {"(Yes.) ", true, true},
		{"He said \"", false, true}, {"He said. \"", true, true}, {"don'", false, false},
		{"e.g. ", false, true}, {"at 3.5. ", true, true}, {"one, ", false, true}, {"Größe ", false, true}, {"¿", true, true},
	} {
		if got := tw.CapitalizeSentences.After(c.before); got != c.sentence {
			t.Errorf("sentences after %q: %v", c.before, got)
		}
		if got := tw.CapitalizeWords.After(c.before); got != c.words {
			t.Errorf("words after %q: %v", c.before, got)
		}
		if tw.CapitalizeNone.After(c.before) {
			t.Errorf("none after %q", c.before)
		}
	}
}

func TestCapitalization(t *testing.T) {
	f := startForm(t)
	f.a.TextCapitalization = tw.CapitalizeSentences
	page := func(letter rune) { // which case is up
		t.Helper()
		if _, _, ok := f.app.FindKey(letter); !ok {
			t.Errorf("after %q there is no key %q", f.a.Controller.Text(), letter)
		}
	}
	f.open(f.a)
	for _, r := range "Hi there. A" {
		f.key(r) // fails if the keyboard shows the other case
	}
	page('a')
	f.key(tw.DeleteKey) // the sentence starts here again
	page('A')
	f.key(tw.ShiftKey) // against the keyboard's idea
	f.key('b')
	page('b')
	if got := f.a.Controller.Text(); got != "Hi there. b" {
		t.Errorf("typed %q", got)
	}

	// Two taps lock the capitals, also where they were on already.
	f.a.Controller.SetText("")
	page('A')
	f.wait(40)
	f.key(tw.ShiftKey)
	f.key(tw.ShiftKey)
	f.key('N')
	f.key('O')
	f.key(tw.ShiftKey)
	page('a')

	// Back from the symbols, and at another place of the cursor.
	f.a.Controller.SetText("")
	f.key(tw.PageKey)
	f.key('1')
	f.key('.')
	f.key(' ')
	f.key(tw.PageKey)
	page('A')
	f.app.Press(tw.KeyLeft)
	page('a')

	// The other field has no capitals.
	f.a.Controller.SetText("")
	f.open(f.b)
	page('a')
	f.open(f.a)
	page('A')
}

func TestFieldStaysVisible(t *testing.T) {
	f := startForm(t)
	view := func(b *tw.TextField) (y0, y1 int) {
		at := f.offset()
		return b.Bounds().Y0 - at, b.Bounds().Y1 - at
	}
	f.open(f.b)
	if y0, y1 := view(f.b); y0 < 0 || y1 > 800-tw.KeyboardHeight {
		t.Errorf("the lower field is at %d to %d", y0, y1)
	}
	f.open(f.a)
	if y0, y1 := view(f.a); y0 < 0 || y1 > 800-tw.KeyboardHeight {
		t.Errorf("the upper field is at %d to %d", y0, y1)
	}

	// The end of the page stays reachable, and nothing is left behind.
	f.open(f.b)
	f.key('a')
	f.key(tw.EnterKey)
	f.wait(200)
	if f.last != "a" {
		t.Errorf("submitted %q", f.last)
	}
	if got, want := f.offset(), f.b.Bounds().Y1+100-800; got != want {
		t.Errorf("without the keyboard the page is at %d, want %d", got, want)
	}
}

func (f *form) offset() int { return f.a.Bounds().Y0 - f.app.OnScreen(f.a).Y0 }

func TestEditing(t *testing.T) {
	f := startForm(t)
	c := f.a.Controller
	f.open(f.a)
	f.app.Type("Größe")
	for range 2 {
		f.app.Press(tw.KeyLeft)
	}
	f.app.Press(tw.KeyBackspace)
	f.app.Type("oo")
	if c.Text() != "Grooße" {
		t.Errorf("got %q", c.Text())
	}
	r := f.app.OnScreen(f.a)
	f.tap(r.X0+17, r.Y0+40) // at the start
	f.app.Type("1")
	f.tap(r.X1-20, r.Y0+40) // past the end
	f.app.Type("2")
	if c.Text() != "1Grooße2" {
		t.Errorf("got %q", c.Text())
	}
	c.SetText(strings.Repeat("long ", 40))
	f.app.Type("!")
	f.step()
	if !strings.HasSuffix(c.Text(), "long !") {
		t.Errorf("got %q", c.Text())
	}
	f.b.Focus()
	f.app.Type("1234")
	f.app.Type("56")
	f.app.Type("ü")
	f.app.Type("x")
	if got := f.b.Controller.Text(); got != "1234ü" {
		t.Errorf("with a limit of 5: %q", got)
	}
	for range 9 {
		f.app.Press(tw.KeyBackspace)
		f.app.Press(tw.KeyRight)
	}
	if got := f.b.Controller.Text(); got != "" {
		t.Errorf("after deleting everything: %q", got)
	}
}

// The screen must be right in every state, also while the keyboard slides.
func TestKeyboardPartialPaintMatchesFull(t *testing.T) {
	const w, h = 240, 500
	for seed := range int64(8) {
		rnd := rand.New(rand.NewSource(seed))
		problem := tw.NewValue("")
		var fields []*tw.TextField
		col := &tw.Column{CrossAxisAlignment: tw.CrossAxisStretch, Spacing: 10}
		for i := range 5 {
			fields = append(fields, &tw.TextField{Label: "Field", ObscureText: i%2 == 1, Error: problem,
				KeyboardType: tw.KeyboardType(i % 4), TextCapitalization: tw.TextCapitalization(i % 3)})
			col.Children = append(col.Children, fields[i], &tw.Container{Color: paint.Hex(0x80C0FF), Height: 30 + 20*i})
		}
		var body tw.Widget = &tw.SingleChildScrollView{Child: col}
		if seed%2 == 1 {
			body = &tw.Center{Child: col}
		}
		r := start(t, w, h, &tw.Scaffold{AppBar: &tw.AppBar{Title: "T"}, Body: body})
		x, y, up := 0, 0, 0
		for round := range 1500 {
			switch rnd.Intn(14) {
			case 0, 1, 2:
				r.s.Down, x, y = !r.s.Down, rnd.Intn(w), rnd.Intn(h)
			case 3:
				if rnd.Intn(4) == 0 {
					fields[rnd.Intn(5)].Focus()
				}
			case 4:
				if rnd.Intn(8) == 0 {
					r.app.Unfocus()
				}
			case 5:
				r.app.Type([]string{"a", "W", "ß", "long text"}[rnd.Intn(4)])
			case 6:
				r.app.Press(tw.Key(rnd.Intn(4)))
			case 7:
				problem.Set([]string{"", "Wrong"}[rnd.Intn(2)])
			case 8:
				if rnd.Intn(9) == 0 {
					r.app.SetTheme(looks[rnd.Intn(len(looks))])
				}
			}
			x, y = x+rnd.Intn(9)-4, y+rnd.Intn(9)-4
			r.s.X, r.s.Y = min(max(x, 0), w-1), min(max(y, 0), h-1)
			r.step()
			if _, ky, _ := r.app.FindKey(' '); ky < h {
				up++
			}
			got := append([]uint16(nil), r.s.Pixels()...)
			r.app.RepaintAll()
			if drawn, err := r.app.Step(); !drawn || err != nil {
				t.Fatal(drawn, err)
			}
			for i, want := range r.s.Pixels() {
				if got[i] != want {
					t.Fatalf("seed %d round %d: pixel %d, %d was %04x, want %04x", seed, round, i%w, i/w, got[i], want)
				}
			}
		}
		if up < 300 || up > 1400 {
			t.Errorf("weak test: the keyboard was up in %d of 1500 rounds", up)
		}
	}
}

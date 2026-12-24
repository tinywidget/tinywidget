package tinywidget

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// KeyboardType is what a TextField is for, so that the keyboard has the right
// keys at hand. It doesn't limit the text, which can also come from
// SetText or a real keyboard.
type KeyboardType uint8

const (
	KeyboardText   KeyboardType = iota
	KeyboardEmail               // with @, _ and - next to the letters
	KeyboardURL                 // with /, : and - next to the letters
	KeyboardNumber              // wide keys: digits, and only - , . besides
)

// TextCapitalization is when the keyboard turns on Shift by itself. The user
// can turn it off again, so this doesn't limit what the text can be.
type TextCapitalization uint8

const (
	CapitalizeNone      TextCapitalization = iota
	CapitalizeSentences                    // the first letter of each sentence
	CapitalizeWords                        // the first letter of each word
)

// after reports whether a letter typed after s should be a capital.
func (c TextCapitalization) after(s string) bool {
	if c == CapitalizeNone {
		return false
	}
	s = strings.TrimRight(s, "\"'([{<“‘«¿¡")
	before := strings.TrimRightFunc(s, unicode.IsSpace)
	if before == "" {
		return true
	}
	if len(before) == len(s) { // inside a word
		return false
	}
	if c == CapitalizeWords {
		return true
	}
	before = strings.TrimRight(before, "\"')]}>”’»")
	end, n := utf8.DecodeLastRuneInString(before)
	switch end {
	case '!', '?', '…':
		return true
	case '.':
		// Not after "e.g.", which has a point before its last letters too.
		before = before[:len(before)-n]
		word := strings.TrimRightFunc(before, unicode.IsLetter)
		return len(word) == len(before) || !strings.HasSuffix(word, ".")
	}
	return false
}

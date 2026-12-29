package pattern

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

const (
	marksEach = 1 << 12 // for pairs, and as many again for triples
	singles   = 2 * marksEach
	kelvin    = '\u212A'
	longS     = '\u017F'
)

// table marks each letter of a text, every two neighbours and every three. Two of
// these can share a mark, which only costs time.
type table [(singles + 256) / 64]uint64

func pair(a, b byte) uint16 {
	return (uint16(a)*61 ^ uint16(b)*7) & (marksEach - 1)
}

func triple(a, b, c byte) uint16 {
	return (uint16(a)*997^uint16(b)*131^uint16(c)*17)&(marksEach-1) | marksEach
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func (t *table) set(mark uint16)      { t[mark/64] |= 1 << (mark % 64) }
func (t *table) has(mark uint16) bool { return t[mark/64]&(1<<(mark%64)) != 0 }

// word is the marks of letters that stand together in a match.
type word []uint16

// rarity is higher for a word that fewer texts hold.
func (w word) rarity() int {
	n := 0
	for _, mark := range w {
		switch {
		case mark >= singles:
			n++
		case mark >= marksEach:
			n += 3
		default:
			n += 2
		}
	}
	return n
}

// possible is false only when s can't hold a match.
func (p *Pattern) possible(s string) bool {
	words := p.words()
	if words == nil {
		return true
	}
	var t table
	var a, b byte
	for i := 0; i < len(s); i++ {
		c := lower(s[i])
		// ſ and the Kelvin sign count as an s and a k when upper and lower case are the same
		if c == 0xC5 && i+1 < len(s) && s[i+1] == 0xBF || c == 0xE2 && i+2 < len(s) && s[i+1] == 0x84 && s[i+2] == 0xAA {
			return true
		}
		t.set(singles + uint16(c))
		if i > 0 {
			t.set(pair(b, c))
		}
		if i > 1 {
			t.set(triple(a, b, c))
		}
		a, b = b, c
	}
	return slices.ContainsFunc(words, func(w word) bool {
		return !slices.ContainsFunc(w, func(mark uint16) bool { return !t.has(mark) })
	})
}

// marks leaves out what other bytes can match too: é, because É is the same letter, and
// the sign for broken bytes.
func marks(text string) word {
	var out word
	var run []byte
	flush := func() {
		switch len(run) {
		case 1:
			out = append(out, singles+uint16(run[0]))
		case 2:
			out = append(out, pair(run[0], run[1]))
		}
		for i := 2; i < len(run); i++ {
			out = append(out, triple(run[i-2], run[i-1], run[i]))
		}
		run = run[:0]
	}
	for _, r := range text {
		switch {
		case r <= unicode.MaxASCII:
			run = append(run, lower(byte(r)))
		case unicode.SimpleFold(r) == r && r != utf8.RuneError:
			run = append(run, string(r)...)
		default:
			flush()
		}
	}
	flush()
	return out
}

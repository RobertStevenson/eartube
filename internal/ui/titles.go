package ui

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// asciiFor spells out common characters that do not decompose into ASCII.
var asciiFor = map[rune]string{
	'‘': "'", '’': "'", '‚': "'", '“': `"`, '”': `"`, '„': `"`, '«': `"`, '»': `"`,
	'‐': "-", '‑': "-", '‒': "-", '–': "-", '—': "-", '―': "-", '−': "-",
	'•': "-", '·': "-", '‖': "|", '│': "|", '⁄': "/", '×': "x",
	'【': "[", '】': "]", '「': `"`, '」': `"`, '。': ".", '、': ",",
	'ß': "ss", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE", 'ø': "o", 'Ø': "O",
	'đ': "d", 'Đ': "D", 'ł': "l", 'Ł': "L", 'þ': "th", 'Þ': "Th", 'ı': "i",
}

// noASCII stands in for a title with nothing in it that can be shown.
const noASCII = "(non-ASCII title)"

// plainTitles is a comma-separated list of titles, each made plain.
func plainTitles(titles []string) string {
	out := make([]string, len(titles))
	for i, t := range titles {
		out[i] = plainTitle(t)
	}
	return strings.Join(out, ", ")
}

// plainTitle is a video or playlist title as shown on screen: ASCII only.
// Accented and styled letters become plain ones, and anything else (emoji,
// other scripts) is dropped. Only the display changes: the title that is
// stored and exported stays as YouTube gave it.
func plainTitle(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	// NFKD splits "é" into "e" plus an accent, and turns styled letters such
	// as fullwidth or mathematical bold into ordinary ones.
	for _, r := range norm.NFKD.String(s) {
		switch {
		case r >= ' ' && r <= '~':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteByte(' ')
		default:
			b.WriteString(asciiFor[r])
		}
	}
	// Dropping characters can leave double spaces behind.
	out := strings.Join(strings.Fields(b.String()), " ")
	if out == "" {
		return noASCII
	}
	return out
}

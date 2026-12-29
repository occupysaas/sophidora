package search

import (
	"iter"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// A word is a run of letters and digits, without accents and in lower case. Some
// languages don't put spaces between words. Each two neighbours are a word there,
// and the last character is one by itself. So any part of such a text is found,
// and a single character as the beginning of a pair.

const (
	// longest is how much of a word counts, in bytes.
	longest = 100
	// places is how often a word counts in one text.
	places = 16
	// mostWords is a bit less than PostgreSQL can keep for one text.
	mostWords = 900_000
	mostTerms = 20
)

type word struct {
	text string
	// Where it is in the text. One character of a pair ends at first.
	start, first, end int
}

func together(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) ||
		r == 'ー' || r == '\uff70' || r == '\uff9e' || r == '\uff9f'
}
func isMark(r rune) bool { return unicode.Is(unicode.M, r) || r == '\uff9e' || r == '\uff9f' }
func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || isMark(r) }

// plain has letters that Unicode doesn't take apart, and that people type without
// their stroke.
var plain = strings.NewReplacer("ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "ł", "l", "đ", "d", "ð", "d", "þ", "th", "ı", "i", "ς", "σ")

// fold makes the same of what most people take for the same.
func fold(text string) string {
	out := strings.Map(func(r rune) rune {
		switch {
		case r >= 0x300 && r <= 0x36f, // accents of Latin, Greek and Cyrillic
			r >= 0x591 && r <= 0x5c7, r >= 0x64b && r <= 0x65f, r == 0x670, r == 0x640: // vowels of Hebrew and Arabic
			return -1
		case !inWord(r):
			return -1
		}
		return r
	}, norm.NFKD.String(strings.ToLower(text)))
	out = norm.NFC.String(plain.Replace(out))
	if len(out) > longest {
		out = strings.ToValidUTF8(out[:longest], "")
	}
	return out
}

// words goes through a text.
func words(text string) iter.Seq[word] {
	return func(yield func(word) bool) {
		for at := 0; at < len(text); {
			r, size := utf8.DecodeRuneInString(text[at:])
			if !inWord(r) {
				at += size
				continue
			}
			start := at
			if !together(r) {
				for at < len(text) {
					r, size := utf8.DecodeRuneInString(text[at:])
					if !inWord(r) || together(r) {
						break
					}
					at += size
				}
				if w := fold(text[start:at]); w != "" && !yield(word{w, start, at, at}) {
					return
				}
				continue
			}
			var before word
			for at < len(text) {
				r, size := utf8.DecodeRuneInString(text[at:])
				if !together(r) {
					break
				}
				start = at
				for at += size; at < len(text); at += size {
					if r, size = utf8.DecodeRuneInString(text[at:]); !isMark(r) {
						break
					}
				}
				this := word{fold(text[start:at]), start, at, at}
				if this.text == "" {
					continue
				}
				if before.text != "" && !yield(word{before.text + this.text, before.start, before.end, this.end}) {
					return
				}
				before = this
			}
			if before.text != "" && !yield(before) {
				return
			}
		}
	}
}

// vector writes the words of a text for PostgreSQL. Those in the title count more.
func vector(title string, weight byte, body string) string {
	found := map[string][]string{}
	var order []string
	size, at := 0, 0
	add := func(text string, weight byte) {
		for w := range words(text) {
			at++
			list := found[w.text]
			if len(list) == places || size > mostWords {
				continue
			}
			if list == nil {
				order = append(order, w.text)
				size += len(w.text) + 8
			}
			size += 2
			// PostgreSQL counts no further.
			found[w.text] = append(list, strconv.Itoa(min(at, 16383))+string(weight))
		}
	}
	add(title, weight)
	add(body, 'D')
	var b strings.Builder
	for _, w := range order {
		// Words are only letters, digits and marks, so nothing needs to be escaped.
		b.WriteString("'" + w + "':" + strings.Join(found[w], ",") + " ")
	}
	return b.String()
}

// terms are the words that someone looks for.
func terms(query string) []string {
	var out []string
	for _, t := range sequence(query) {
		if !slices.Contains(out, t.text) {
			out = append(out, t.text)
		}
	}
	return out[:min(len(out), mostTerms)]
}

// placed is a word and how far it is from the one before.
type placed struct {
	text string
	gap  int
}

// sequence has the words of a query in their order, each as often as it is there.
func sequence(query string) []placed {
	var out []placed
	last, gap := -1, 1
	for w := range words(query) {
		// The last character of several is in the pair before already.
		if w.end == last && w.first == w.end && together([]rune(w.text)[0]) {
			gap++
			continue
		}
		last = w.end
		out = append(out, placed{w.text, gap})
		gap = 1
	}
	return out
}

// condition is what PostgreSQL looks for: all words, or longer ones that begin
// with them.
func condition(terms []string) string { return "'" + strings.Join(terms, "':* & '") + "':*" }

// whole finds any of the words as they are. They count once more. It is a query
// of its own, because ts_rank takes a word and its beginning for the same.
func whole(terms []string) string { return "'" + strings.Join(terms, "' | '") + "'" }

const (
	around = 60  // characters before the first match
	extent = 240 // and all together
)

type piece struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}

// excerpt is the part of a text with the most of the terms, or its beginning.
func excerpt(text string, terms []string) []piece {
	type match struct{ start, end, term int }
	var all []match
	for w := range words(text) {
		for i, t := range terms {
			if strings.HasPrefix(w.text, t) {
				end := w.end
				if w.first < w.end && utf8.RuneCountInString(t) == 1 {
					end = w.first
				}
				all = append(all, match{w.start, end, i})
				break
			}
		}
		if len(all) == 5000 {
			break
		}
	}
	best, most := 0, 0
	for i := range all {
		seen := map[int]bool{}
		for _, m := range all[i:min(len(all), i+100)] {
			if m.end > all[i].start+extent-around {
				break
			}
			seen[m.term] = true
		}
		if len(seen) > most {
			best, most = i, len(seen)
		}
		if most == len(terms) {
			break
		}
	}
	from := 0
	if len(all) > 0 {
		from = all[best].start
		for n := 0; n < around && from > 0; n++ {
			_, size := utf8.DecodeLastRuneInString(text[:from])
			from -= size
		}
		// Not in the middle of a word.
		if space := strings.IndexFunc(text[from:all[best].start], unicode.IsSpace); from > 0 && space >= 0 {
			from += space + 1
		}
	}
	to := from
	for n := 0; n < extent && to < len(text); n++ {
		_, size := utf8.DecodeRuneInString(text[to:])
		to += size
	}
	if to < len(text) {
		if space := strings.LastIndexFunc(text[from:to], unicode.IsSpace); space > extent/2 {
			to = from + space
		}
	}
	var out []piece
	add := func(text string, match bool) {
		if text = strings.Join(strings.FieldsFunc(" "+text+" ", func(r rune) bool { return r == '\n' || r == '\r' || r == '\t' }), " "); len(text) <= 2 {
			return
		}
		out = append(out, piece{text[1 : len(text)-1], match})
	}
	at := from
	for _, m := range all {
		if m.start < at {
			// Pairs overlap.
			if m.end > at && len(out) > 0 && out[len(out)-1].Match && m.end <= to {
				out[len(out)-1].Text += text[at:m.end]
				at = m.end
			}
			continue
		}
		if m.end > to {
			break
		}
		add(text[at:m.start], false)
		if n := len(out); n > 0 && out[n-1].Match && m.start == at {
			out[n-1].Text += text[m.start:m.end]
		} else {
			add(text[m.start:m.end], true)
		}
		at = m.end
	}
	add(text[at:to], false)
	if len(out) == 0 {
		return []piece{}
	}
	if from > 0 {
		out = slices.Insert(out, 0, piece{"… ", false})
	}
	if to < len(text) {
		out = append(out, piece{" …", false})
	}
	return out
}

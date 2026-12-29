package search

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTerms(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Brake pads, BRAKE!":     "brake pads",
		"Straße Ærø Łódź İzmir":  "strasse aero lodz izmir",
		"Cafe\u0301 café":        "cafe",
		"l'été v1.2 disc-brake":  "l ete v1 2 disc brake",
		"שָׁלוֹם":                "שלום",
		"Άνθρωπος":               "ανθρωποσ",
		"й":                      "и",
		"東京都":                    "東京 京都",
		"東":                      "東",
		"ブレーキ":                   "ブレ レー ーキ",
		"ﾌﾞﾚｰｷ":                  "ブレ レー ーキ",
		"がく":                     "がく",
		"パッドpad3枚":               "パッ ッド pad3 枚",
		"브레이크":                   "브레이크",
		"... '\\ &|!:* ":         "",
		strings.Repeat("a", 300): strings.Repeat("a", 100),
	} {
		if got := strings.Join(terms(text), " "); got != want {
			t.Errorf("terms(%q) = %q, want %q", text, got, want)
		}
	}
	if n := len(terms("a b c d e f g h i j k l m n o p q r s t u v w x y z")); n != mostTerms {
		t.Errorf("%d terms", n)
	}
}

func shown(pieces []piece) string {
	var b strings.Builder
	for _, p := range pieces {
		if p.Match {
			b.WriteString("[" + p.Text + "]")
		} else {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func TestExcerpt(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("Nothing here at all. ", 40)
	for _, tt := range [][3]string{
		{"Check the pads.\nThen the brake-pads.", "pad", "Check the [pads]. Then the brake-[pads]."},
		{"Été à Paris", "ete", "[Été] à Paris"},
		{"私は東京都に住む", "東京都", "私は[東京都]に住む"},
		{"私は東京都に住む", "東", "私は[東]京都に住む"},
		{"Only a title", "other", "Only a title"},
		{"", "x", ""},
		{"brake first. " + long + "Then brake pads.", "brake pads", "… at all. Nothing here at all. Nothing here at all. Then [brake] [pads]."},
	} {
		if got := shown(excerpt(tt[0], terms(tt[1]))); got != tt[2] {
			t.Errorf("%.30q for %q = %q, want %q", tt[0], tt[1], got, tt[2])
		}
	}
	if got := shown(excerpt(long, terms("x"))); !strings.HasPrefix(got, "Nothing") || !strings.HasSuffix(got, " …") || len(got) > extent+5 {
		t.Errorf("the beginning = %q", got)
	}
}

func FuzzExcerpt(f *testing.F) {
	f.Add("Check the ﾌﾞﾚｰｷ pads", "ブ")
	f.Add("a\n\tb é\u0301", "b")
	f.Fuzz(func(t *testing.T, text, query string) {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return
		}
		for _, p := range excerpt(text, terms(query)) {
			if !utf8.ValidString(p.Text) || p.Text == "" {
				t.Fatalf("%q", p.Text)
			}
		}
		for w := range words(text) {
			if w.start >= w.end || w.first > w.end || strings.ContainsAny(w.text, `'\ :`) {
				t.Fatalf("%+v", w)
			}
		}
		if strings.Contains(vector(text, 'A', query), "''") {
			t.Fatal("an empty word")
		}
	})
}

func TestVectorFits(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := range 300_000 {
		fmt.Fprintf(&b, "w%d ", i)
	}
	if n := len(vector("", 'A', b.String())); n < 500_000 || n > 3_000_000 {
		t.Errorf("%d bytes", n)
	}
}

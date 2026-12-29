package pageformat

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func samples(t testing.TB) map[string]string {
	files, err := filepath.Glob("testdata/*.xml")
	if err != nil || len(files) == 0 {
		t.Fatal("no samples", err)
	}
	all := map[string]string{}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all[strings.TrimSuffix(filepath.Base(f), ".xml")] = string(text)
	}
	return all
}

func count(n *Node, kinds map[string]int) map[string]int {
	kinds[n.Type]++
	for _, c := range n.Content {
		count(c, kinds)
	}
	return kinds
}

func viaJSON(t testing.TB, doc *Node) *Node {
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var again Node
	if err := json.Unmarshal(text, &again); err != nil {
		t.Fatal(err)
	}
	return &again
}

func TestStoredAndBack(t *testing.T) {
	// How much of each sample is kept as written instead of understood.
	kept := map[string]int{"broken": 1, "layout": 0, "links": 0, "macros": 0, "tables": 1, "tasks": 0, "text": 0}
	for name, source := range samples(t) {
		doc := ToDoc(source)
		if back := ToStorage(viaJSON(t, doc)); !Same(source, back) {
			t.Errorf("%s changed:\n%s\n%s", name, source, back)
		}
		kinds := count(doc, map[string]int{})
		if want, ok := kept[name]; ok && kinds["storage"]+kinds["inlineStorage"] != want {
			t.Errorf("%s: %d parts are kept as written, want %d", name, kinds["storage"]+kinds["inlineStorage"], want)
		}
		t.Log(name, kinds)
	}
}

// Same must notice real differences, or the other tests prove nothing.
func TestSame(t *testing.T) {
	for _, pair := range [][2]string{
		{"<p>a</p>", "<p>b</p>"},
		{"<p>a b</p>", "<p>a  b</p>"},
		{"<p><strong>a</strong></p>", "<p>a</p>"},
		{`<p class="x">a</p>`, "<p>a</p>"},
		{"<p>a</p><p>b</p>", "<p>b</p><p>a</p>"},
		{"<p>a</p>", "<p>a</p><p/>"},
		{`<ac:structured-macro ac:name="x"><ac:parameter ac:name="a">1</ac:parameter></ac:structured-macro>`, `<ac:structured-macro ac:name="x"/>`},
		{"<li>a</li>", "<li><p>a</p></li>"},
	} {
		if Same(pair[0], pair[1]) {
			t.Errorf("no difference seen between %s and %s", pair[0], pair[1])
		}
	}
	if !Same("<p><em><strong>a</strong></em>&nbsp;</p>", "<p><strong><em>a</em></strong>\u00a0</p>\n") {
		t.Error("a difference in writing counts as a change")
	}
}

func TestWordsInUnknownMacroCanBeRead(t *testing.T) {
	doc := ToDoc(samples(t)["macros"])
	last := doc.Content[len(doc.Content)-1]
	if last.Type != "macro" || last.Attrs["name"] != "acme-frame" || last.Content[0].Content[0].Text != "Words inside a macro that nobody knows" {
		t.Errorf("%+v", last)
	}
}

// Every page goes through Gidora's editor, where "Edited. " is typed at the
// start of its first paragraph. Nothing else may change.
func TestEditor(t *testing.T) {
	if _, err := os.Stat("editor/node_modules"); err != nil {
		t.Skip("run npm ci in editor/")
	}
	const typed = "Edited. "
	pages := samples(t)
	docs := map[string]*Node{}
	for name, source := range pages {
		docs[name] = ToDoc(source)
	}
	input, err := json.Marshal(docs)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "editor/edit.ts", typed)
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), os.Stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var edited map[string]struct {
		Doc   *Node
		Typed bool
	}
	if err := json.Unmarshal(output, &edited); err != nil {
		t.Fatal(err)
	}
	if !edited["tables"].Typed || !edited["text"].Typed {
		t.Error("the editor doesn't know the tables or the text, so nothing could be typed")
	}
	for name, source := range pages {
		e := edited[name]
		if e.Doc == nil {
			t.Errorf("%s: the editor refused it", name)
			continue
		}
		back := ToStorage(e.Doc)
		if n := strings.Count(back, typed); e.Typed && n != 1 {
			t.Errorf("%s: the edit is there %d times", name, n)
		}
		if !Same(source, strings.Replace(back, typed, "", 1)) {
			t.Errorf("%s: more than the edit changed:\n%s\n%s", name, source, back)
		}
		t.Log(name, "typed:", e.Typed)
	}
}

// A long page, to see what reading and writing one costs.
func BenchmarkLongPage(b *testing.B) {
	var all strings.Builder
	for _, name := range []string{"text", "tables", "layout", "macros", "tasks", "links"} {
		all.WriteString(samples(b)[name])
	}
	source := strings.Repeat(all.String(), 100)
	doc := ToDoc(source)
	text, err := json.Marshal(doc)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("to document, checked", func(b *testing.B) {
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			ToDoc(source)
		}
	})
	b.Run("to storage", func(b *testing.B) {
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			ToStorage(doc)
		}
	})
	b.Logf("%d bytes as storage format, %d as a document", len(source), len(text))
}

func FuzzKeepsEverything(f *testing.F) {
	for _, source := range samples(f) {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if !utf8.ValidString(source) {
			t.Skip("neither JSON nor PostgreSQL can hold it: whoever reads an export has to repair it first")
		}
		if back := ToStorage(viaJSON(t, ToDoc(source))); !Same(source, back) {
			t.Errorf("changed:\n%q\n%q", source, back)
		}
	})
}

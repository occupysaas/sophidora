package confluence

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// Everything here is made up, from what the guide says.

const descriptor = "#Mon Dec 28 10:00:00 UTC 2026\nsource=cloud\nexportType=space\nspaceKey=BIKE\ntimezoneId=Europe/Berlin\n"

func entry(class, id string, inside ...string) string {
	return fmt.Sprintf("<object class=%q package=\"x\">\n<id name=\"id\">%s</id>\n%s</object>\n", class, id, strings.Join(inside, ""))
}
func value(name, text string) string {
	return fmt.Sprintf("<property name=%q><![CDATA[%s]]></property>\n", name, text)
}
func plain(name, text string) string {
	return fmt.Sprintf("<property name=%q>%s</property>", name, text)
}
func ref(name, id string) string {
	return fmt.Sprintf("<property name=%q class=\"X\" package=\"x\"><id name=\"id\">%s</id>\n</property>\n", name, id)
}
func list(name string, ids ...string) string {
	all := ""
	for _, id := range ids {
		all += fmt.Sprintf("<element class=\"X\" package=\"x\"><id name=\"id\">%s</id>\n</element>\n", id)
	}
	return fmt.Sprintf("<collection name=%q class=\"java.util.Collection\">%s</collection>\n", name, all)
}
func page(id, title string, inside ...string) string {
	return entry("Page", id, append([]string{ref("space", "1"), value("title", title), value("contentStatus", "current"), plain("lastModificationDate", "2026-01-02 03:04:05.678")}, inside...)...)
}
func body(id, of, text string) string {
	return entry("BodyContent", id, value("body", text), ref("content", of), plain("bodyType", "2"))
}

const space = `<object class="Space" package="x"><id name="id">1</id><property name="name"><![CDATA[Bicycles]]></property><property name="key"><![CDATA[BIKE]]></property><property name="homePage" class="Page"><id name="id">10</id></property></object>`

func write(t testing.TB, files map[string]string) string {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "export.zip")
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func entities(objects ...string) string {
	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<hibernate-generic datetime=\"2026-12-28 10:00:00\">\n" + strings.Join(objects, "") + "</hibernate-generic>"
}

func open(t testing.TB, files map[string]string) *Export {
	t.Helper()
	e, err := Open(write(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func read(t *testing.T, objects ...string) *Export {
	t.Helper()
	return open(t, map[string]string{"exportDescriptor.properties": descriptor, "entities.xml": entities(append([]string{space}, objects...)...)})
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// tree writes the pages of the first space, each with its parent.
func tree(e *Export) string {
	var all []string
	for _, p := range e.Spaces[0].Pages {
		all = append(all, p.ParentID+">"+p.ID)
	}
	return strings.Join(all, " ")
}

func notes(e *Export) string {
	var all []string
	for _, n := range e.Notes {
		all = append(all, fmt.Sprintf("%d %s %q", n.Count, n.Text, n.Examples))
	}
	return strings.Join(all, "\n")
}

func TestTree(t *testing.T) {
	t.Parallel()
	e := read(t,
		// Before its parent, and in the wrong order.
		page("13", "Wheels", ref("parent", "10"), plain("position", "2")),
		page("12", "Brakes", ref("parent", "10"), plain("position", "1")),
		// Without positions these go by title, after the others.
		page("15", "b", ref("parent", "10"), plain("position", "")), page("14", "C", ref("parent", "10")), page("9", "a", ref("parent", "10")),
		// Only the parent knows about this one, with the other spelling.
		page("16", "Pads", plain("version", "2")), page("10", "Home", list("childrens", "12", "13")), page("17", "Discs", ref("parent", "12")),
		entry("Page", "18", ref("space", "1"), value("title", "Old pads"), ref("originalVersion", "16")),
		page("19", "Below an old version", ref("parent", "18")),
		page("20", "Lost", ref("parent", "999")),
		page("21", "Hen", ref("parent", "22")), page("22", "Egg", ref("parent", "21")), page("23", "Itself", ref("parent", "23")),
	)
	equal(t, "home", e.Spaces[0].HomeID, "10")
	equal(t, "tree", tree(e), ">22 22>21 >10 10>12 12>17 10>13 10>9 10>15 10>14 >23 >20 >16 16>19")
	equal(t, "notes", notes(e), `2 Pages that are below themselves. They go to the top of the space. ["Egg" "Itself"]
1 Pages whose parent isn't in the export. They go to the top of the space. ["Lost"]`)
}

// Ids are only text to us.
func TestStrangeIds(t *testing.T) {
	t.Parallel()
	e := read(t, page("top of 1", "Home"), page("", "Nothing"), page("11", "Pads", ref("parent", "top of 1")))
	equal(t, "pages", len(e.Spaces[0].Pages), 3)
}

func TestParentKnowsChild(t *testing.T) {
	t.Parallel()
	e := read(t, page("10", "Home", list("children", "11")), page("11", "Pads"))
	equal(t, "tree", tree(e), ">10 10>11")
}

func TestVersions(t *testing.T) {
	t.Parallel()
	old := func(id, number, date string, inside ...string) string {
		return entry("Page", id, append([]string{ref("space", "1"), value("title", "Old "+id), plain("version", number), plain("lastModificationDate", date)}, inside...)...)
	}
	e := read(t,
		old("30", "2", "2026-01-03 00:00:00.000", ref("originalVersion", "10")),
		old("31", "1", "2026-01-01 00:00:00.000", plain("originalVersionId", "10"), value("versionComment", "First")),
		// The number is there twice, and only the page says that this is its version.
		old("29", "2", "2026-01-02 00:00:00.000", plain("originalVersionId", "")),
		old("40", "1", "2026-01-02 00:00:00.000", ref("originalVersion", "999")),
		entry("Page", "41", ref("space", "1"), value("title", "My draft"), value("contentStatus", "draft"), ref("originalVersion", "10")),
		entry("Page", "42", ref("space", "1"), value("title", "Bin"), value("contentStatus", "deleted")),
		page("10", "Home", plain("version", "3"), list("historicalVersions", "29"), `<property name="lastModifier" class="ConfluenceUserImpl"><id name="key"><![CDATA[aa01]]></id></property>`),
		`<object class="ConfluenceUserImpl" package="x"><id name="key"><![CDATA[aa01]]></id><property name="name"><![CDATA[mei]]></property><property name="email"/></object>`,
		body("50", "10", "<p>New</p>"), body("51", "31", "<p>Old</p>"),
	)
	p := e.Spaces[0].Pages[0]
	var ids, numbers []string
	for _, v := range p.Versions {
		ids, numbers = append(ids, v.ID), append(numbers, fmt.Sprint(v.Number))
	}
	equal(t, "versions", ids, "[31 29 30 10]")
	equal(t, "numbers", numbers, "[1 2 3 4]")
	equal(t, "note", p.Versions[0].Message, "First")
	equal(t, "author", e.People[p.Newest().Author].Name, "mei")
	equal(t, "date", p.Versions[0].Created.Format("2006-01-02T15:04:05Z07:00"), "2026-01-01T00:00:00Z")
	for i, want := range map[int]string{0: "<p>Old</p>", 3: "<p>New</p>"} {
		text, err := e.Read(p.Versions[i].Text)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "text", text, want)
	}
	equal(t, "pages", len(e.Spaces[0].Pages), 1)
	equal(t, "notes", notes(e), `1 Drafts. They are left out. ["My draft"]
1 Old versions of pages that aren't in the export. They are left out. ["Old 40"]
1 Pages in the trash. They are left out. ["Bin"]
1 Pages with a version number that is there twice. The versions are put in order by date. ["Home"]`)
}

func TestTimes(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]string{"source=cloud\n": "2025-07-02T03:04:05Z", "": "2025-07-02T01:04:05Z"} {
		e := open(t, map[string]string{"exportDescriptor.properties": source + "exportType=space\nspaceKey=BIKE\ntimezoneId=Europe/Berlin\n",
			"entities.xml": entities(space, page("10", "Home", value("lastModificationDate", "2025-07-02 03:04:05.678")))})
		equal(t, "time with "+source, e.Spaces[0].Pages[0].Newest().Created.UTC().Format("2006-01-02T15:04:05Z07:00"), want)
	}
}

func TestFilesCommentsAndPermissions(t *testing.T) {
	t.Parallel()
	file := func(id, number string, inside ...string) string {
		return entry("Attachment", id, append([]string{value("title", "plan.pdf"), value("contentType", "application/pdf"), plain("fileSize", "3"), plain("version", number)}, inside...)...)
	}
	e := open(t, map[string]string{"exportDescriptor.properties": descriptor, "attachments/10/60/2": "new", "attachments/10/60/1": "old", "entities.xml": entities(space,
		page("10", "Home", list("attachments", "60"), list("comments", "70")),
		// This doesn't say where it belongs. The page does.
		file("60", "2"), file("61", "1", ref("originalVersion", "60")), file("62", "1", ref("originalVersion", "60")),
		file("63", "1", ref("containerContent", "10")), file("64", "1", ref("content", "999")),
		entry("Comment", "70", value("contentStatus", "current")), entry("Comment", "71", ref("containerContent", "10"), ref("parent", "70")),
		body("80", "70", "<p>Nice</p>"),
		entry("SpacePermission", "90", ref("space", "1"), value("type", "VIEWSPACE"), value("allUsersSubject", "anonymous-users")),
		entry("SpacePermission", "91", ref("space", "1"), value("type", "EDITSPACE"), value("group", "mechanics")),
		entry("ContentPermission", "92", value("type", "View"), value("userName", "Mei"), ref("owningSet", "93")),
		entry("ContentPermissionSet", "93", value("type", "View"), ref("owningContent", "10")),
		`<object class="InternalUser" package="x"><id name="id">5</id><property name="name"><![CDATA[mei]]></property><property name="displayName"><![CDATA[Mei Tan]]></property><property name="emailAddress"><![CDATA[mei@example.com]]></property></object>`,
		`<object class="ConfluenceUserImpl" package="x"><id name="key"><![CDATA[aa01]]></id><property name="name"><![CDATA[mei]]></property></object>`,
		entry("Notification", "95"), entry("BlogPost", "96", ref("space", "1"), value("title", "News")),
	)})
	p := e.Spaces[0].Pages[0]
	equal(t, "files", len(p.Files), 2)
	equal(t, "versions, each once", len(p.Files[0].Versions), 2)
	equal(t, "path", p.Files[0].Versions[1].Path, "attachments/10/60/2")
	r, err := e.OpenFile(p.Files[0].Versions[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	equal(t, "content", string(data), "new")
	if _, err := e.OpenFile("attachments/../x"); !os.IsNotExist(err) {
		t.Error("it opened a file that isn't there")
	}
	equal(t, "answer", p.Comments[1].ParentID, "70")
	equal(t, "permissions", e.Spaces[0].Permissions, "[{VIEWSPACE   true false false} {EDITSPACE  mechanics false false false}]")
	equal(t, "restriction", p.Restrictions, "[{View aa01  false false false}]")
	equal(t, "person", *e.People["aa01"], "{aa01 mei Mei Tan mei@example.com}")
	equal(t, "people", len(e.People), 1)
	equal(t, "not read", e.Others, "map[Notification:1]")
	equal(t, "blog posts", e.Spaces[0].Posts, 1)
	equal(t, "notes", notes(e), `1 Files of something that isn't in the export. They are left out. ["plan.pdf"]
1 Versions of files that are listed, but aren't in the export. ["plan.pdf"]`)
}

func TestBrokenCharacters(t *testing.T) {
	t.Parallel()
	text := "<p>a\x02b\x08c&#2;d\uffffe\xffו&#xE9;&#x1F6B2; &#; &amp;</p>"
	e := open(t, map[string]string{" exportDescriptor.properties": descriptor, " entities.xml": entities(space, page("10", "Home &#1; x\x1f"), body("50", "10", text))})
	p := e.Spaces[0].Pages[0]
	got, err := e.Read(p.Newest().Text)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "text", got, "<p>abcde\ufffdו&#xE9;&#x1F6B2; &#; &amp;</p>")
	equal(t, "title", p.Title, "Home  x")
	equal(t, "fixed", e.Fixed, 7)

	// However few bytes arrive at once.
	data, err := io.ReadAll(newCleaner(iotest.OneByteReader(strings.NewReader(text))))
	if err != nil || string(data) != got {
		t.Errorf("one byte at a time = %q, %v", data, err)
	}
	data, err = io.ReadAll(iotest.OneByteReader(newCleaner(strings.NewReader(text))))
	if err != nil || string(data) != got {
		t.Errorf("into one byte at a time = %q, %v", data, err)
	}
}

func TestEndOfCDATA(t *testing.T) {
	t.Parallel()
	e := read(t, page("10", "Home"), body("50", "10", "<ac:plain-text-body><![CDATA[a[b[1]] > 2]] ><![CDATA[>]] ></ac:plain-text-body>"))
	got, err := e.Read(e.Spaces[0].Pages[0].Newest().Text)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "text", got, "<ac:plain-text-body><![CDATA[a[b[1]] > 2]]><![CDATA[>]]></ac:plain-text-body>")
}

func TestOtherSpaces(t *testing.T) {
	t.Parallel()
	other := strings.NewReplacer(">1<", ">2<", "BIKE", "CAR", ">10<", ">20<").Replace(space)
	objects := entities(space, other, page("10", "Home"), entry("Page", "20", ref("space", "2"), value("title", "Cars")))
	e := open(t, map[string]string{"exportDescriptor.properties": strings.Replace(descriptor, "BIKE", "bike", 1), "entities.xml": objects})
	equal(t, "spaces", len(e.Spaces), 1)
	equal(t, "notes", notes(e), `1 Other spaces are in the file, although one was exported. Confluence does that sometimes. They are left out. ["CAR"]`)
	e = open(t, map[string]string{"exportDescriptor.properties": "exportType=all\n", "entities.xml": objects})
	equal(t, "spaces of a site", len(e.Spaces), 2)
	equal(t, "from a server", e.Cloud, false)
	equal(t, "notes", notes(e), "")
}

func TestRefused(t *testing.T) {
	t.Parallel()
	whole := entities(space, page("10", "Home"))
	for name, tt := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no entities":     {map[string]string{"a.txt": "a"}, "no entities.xml"},
		"another file":    {map[string]string{"entities.xml": "<html></html>"}, "hibernate-generic"},
		"empty":           {map[string]string{"entities.xml": ""}, "ends too early"},
		"incomplete":      {map[string]string{"entities.xml": whole[:len(whole)-60]}, "ends too early"},
		"not well-formed": {map[string]string{"entities.xml": "<hibernate-generic><object></id></object></hibernate-generic>"}, "can't be read"},
	} {
		if _, err := Open(write(t, tt.files)); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want an error with %q", name, err, tt.want)
		}
	}
	path := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(path, []byte("no zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Error("it took a file that isn't a zip")
	}
}

// A value that never ends must not fill the memory.
func TestHugeValue(t *testing.T) {
	t.Parallel()
	endless := io.MultiReader(strings.NewReader(`<hibernate-generic><object class="Page"><property name="title"><![CDATA[`), forever{})
	if err := readObjects(endless, func(*object) error { return nil }); err == nil || !strings.Contains(err.Error(), "100 MB") {
		t.Errorf("readObjects = %v", err)
	}
}

type forever struct{}

func (forever) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

func TestReport(t *testing.T) {
	t.Parallel()
	e := read(t, page("10", "Home"), page("11", "Brakes", ref("parent", "10")), page("12", "Old\u009b[2J", ref("parent", "10")), page("13", "Broken", ref("parent", "10")), page("14", "None", ref("parent", "10")),
		body("50", "10", `<ac:structured-macro ac:name="toc"/><p><ac:structured-macro ac:name="status"/></p><ac:structured-macro ac:name="toc"/><ac:structured-macro ac:name="jira"/>`),
		body("51", "11", `<ac:structured-macro ac:name="code"><ac:plain-text-body><![CDATA[x]] ></ac:plain-text-body></ac:structured-macro><acme:map/>`),
		entry("BodyContent", "52", value("body", "h1. Old"), ref("content", "12"), plain("bodyType", "0")), body("53", "13", "<p>"), entry("Notification", "95"))
	var out strings.Builder
	if err := e.Report(&out); err != nil {
		t.Fatal(err)
	}
	want := `Export of a space from Confluence Cloud
Made: "Mon Dec 28 10:00:00 UTC 2026"

In the export
        5  pages in "Bicycles" (BIKE)
        0  old versions of these pages
        0  files, and 0 old versions of them
        0  comments
        0  pages with labels
        0  permissions of spaces
        0  pages that only some people may see or edit
        0  people who wrote pages, 0 of them without an email address

Macros that Sophidora shows
        2  "toc"
        1  "code"
        1  "status"

Macros that it doesn't show yet. They are kept, and their text and settings are shown under their name.
        1  "jira"

Other content that Sophidora doesn't know. It is kept as it was written, and shown as a placeholder.
        1  "acme:map"

Not read, by the name that Confluence uses
        1  "Notification"

Worth a look
        1  Pages in the old wiki markup. They arrive as plain text.
             "Old\u009b[2J"
        1  Pages that can't be read. They are kept whole, but can't be edited in the app.
             "Broken"
        1  Pages without a text. They arrive empty.
             "None"
`
	if out.String() != want {
		t.Errorf("report:\n%s\nwant:\n%s", out.String(), want)
	}
}

// Whatever is in the file, it must be read or refused, and every page must be
// there once, after its parent.
func FuzzOpen(f *testing.F) {
	f.Add(entities(space, page("10", "Home", list("children", "11")), page("11", "a", ref("parent", "10")), page("12", "b", ref("originalVersion", "11"), plain("version", "1")), body("50", "10", "<p>a</p>")))
	f.Add(entities(space, page("21", "Hen", ref("parent", "22")), page("22", "Egg", ref("parent", "21"), ref("originalVersion", "21"))))
	f.Fuzz(func(t *testing.T, text string) {
		e, err := Open(write(t, map[string]string{"entities.xml": text}))
		if err != nil {
			return
		}
		defer func() { _ = e.Close() }()
		seen := map[string]bool{"": true}
		for _, s := range e.Spaces {
			for _, p := range s.Pages {
				if seen[p.ID] && p.ID != "" || !seen[p.ParentID] || len(p.Versions) == 0 {
					t.Fatalf("page %q below %q", p.ID, p.ParentID)
				}
				seen[p.ID] = true
			}
		}
		if err := e.Report(io.Discard); err != nil {
			t.Fatal(err)
		}
	})
}

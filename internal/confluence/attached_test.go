package confluence

import (
	"archive/zip"
	"bytes"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func attached(id, title, number string, inside ...string) string {
	return entry("Attachment", id, append([]string{value("title", title), plain("version", number), ref("containerContent", "10")}, inside...)...)
}

const filesSQL = `SELECT concat_ws(' ', a.title, a.version, v.number, u.name, to_char(v.created_at, 'YYYY'), v.comment, convert_from(p.data, 'UTF8'), f.unused_since)
	FROM attachments a JOIN attachment_versions v ON v.attachment_id = a.id JOIN users u ON u.id = v.author_id JOIN stored_files f ON f.id = v.file_id LEFT JOIN stored_pieces p ON p.file_id = f.id ORDER BY a.id, v.number`

func withFiles(t *testing.T) *Export {
	t.Helper()
	return open(t, map[string]string{"exportDescriptor.properties": descriptor,
		"attachments/10/60/1": "one", "attachments/10/60/3": "three", "attachments/10/61/1": "other", "attachments/10/62/1": "old", "attachments/10/64/1": "",
		"entities.xml": entities(space, page("10", "Home"), user("u1", "mei"),
			attached("60", "plan.pdf", "3", ref("lastModifier", "u1"), plain("lastModificationDate", "2025-02-01 00:00:00.000"), value("versionComment", "Better")),
			attached("70", "plan.pdf", "1", ref("originalVersion", "60"), ref("creator", "u1"), plain("creationDate", "2024-02-01 00:00:00.000")),
			attached("71", "plan.pdf", "2", ref("originalVersion", "60"), ref("creator", "u1"), plain("creationDate", "2024-03-01 00:00:00.000")),
			attached("61", "plan.pdf", "1", ref("creator", "u1"), plain("creationDate", "2023-02-01 00:00:00.000")),
			attached("62", "x/pad.png", "2", ref("creator", "u1"), plain("creationDate", "2023-02-01 00:00:00.000")),
			attached("72", "pad.png", "1", ref("originalVersion", "62"), ref("creator", "u1"), plain("creationDate", "2022-02-01 00:00:00.000")),
			attached("63", "gone.txt", "1"),
			attached("64", "empty.txt", "1", ref("creator", "u1"), plain("creationDate", "2023-02-01 00:00:00.000")),
			attached("65", "bin.txt", "1", value("contentStatus", "deleted")))})
}

func TestImportFiles(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	out := importAll(t, withFiles(t), db, ImportOptions{Owner: owner})
	equal(t, "files", rows(t, db, filesSQL), strings.Join([]string{
		"plan.pdf 3 1 mei 2024  one", "plan.pdf 3 3 mei 2025 Better three", "plan (2).pdf 1 1 mei 2023  other", "pad.png 1 1 mei 2022  old", "empty.txt 1 1 mei 2023 "}, "\n"))
	for _, want := range []string{"1 pages with 1 versions, 4 files and 0 comments", "1  " + filesGone + "\n             \"gone.txt\"", "1  " + filesOlder, "2  " + filesNamed} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	other, owner := owned(t)
	importAll(t, withFiles(t), other, ImportOptions{Owner: owner, Versions: 1})
	equal(t, "only the newest", rows(t, other, "SELECT concat_ws(' ', a.title, v.number) FROM attachments a JOIN attachment_versions v ON v.attachment_id = a.id ORDER BY a.id, v.number"), "plan.pdf 3\nplan (2).pdf 1\nempty.txt 1")
}

// The rest of a space arrives, also if a part of the zip file is damaged.
func TestImportBrokenFile(t *testing.T) {
	t.Parallel()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, text := range map[string]string{"exportDescriptor.properties": descriptor, "attachments/10/61/1": "good",
		"entities.xml": entities(space, page("10", "Home"), attached("60", "bad.txt", "1"), attached("61", "good.txt", "1"))} {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(text))
	}
	w, err := z.CreateRaw(&zip.FileHeader{Name: "attachments/10/60/1", Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte("good")), CompressedSize64: 4, UncompressedSize64: 4})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("evil"))
	path := filepath.Join(t.TempDir(), "export.zip")
	if err := errorsIn(z.Close(), os.WriteFile(path, data.Bytes(), 0o600)); err != nil {
		t.Fatal(err)
	}
	e, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	db, owner := owned(t)
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	if !strings.Contains(out, filesBroken) || !strings.Contains(out, "bad.txt, version 1") {
		t.Errorf("it doesn't name the broken file:\n%s", out)
	}
	equal(t, "files", rows(t, db, "SELECT title FROM attachments"), "good.txt")
	equal(t, "nothing is left of the other", rows(t, db, "SELECT count(*)::text FROM stored_files"), "1")
}

func errorsIn(all ...error) error {
	for _, err := range all {
		if err != nil {
			return err
		}
	}
	return nil
}

func said(id, text string, inside ...string) string {
	return entry("Comment", id, append([]string{ref("containerContent", "10"), ref("creator", "u1"), plain("creationDate", "2025-01-01 00:00:00.000")}, inside...)...) + body("9"+id, id, "<p>"+text+"</p>")
}

func TestImportComments(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	about := func(id, of, name, text string) string {
		return entry("ContentProperty", id, value("name", name), value("stringValue", text), ref("content", of))
	}
	e := read(t, user("u1", "mei"), user("u2", "kim"), page("10", "Home"),
		body("50", "10", `<p>Check <ac:inline-comment-marker ac:ref="aa">the pads</ac:inline-comment-marker>.</p>`),
		// A reply can have a lower number than what it answers.
		said("20", "Two", ref("parent", "30")), said("30", "One", ref("lastModifier", "u2"), plain("version", "2"), plain("lastModificationDate", "2025-05-01 00:00:00.000")),
		said("31", "Before", ref("originalVersion", "30"), plain("version", "1")),
		said("21", "Three", ref("parent", "20")), said("22", "Lost", ref("parent", "999")),
		said("23", "Round", ref("parent", "24")), said("24", "And round", ref("parent", "23")),
		said("25", "Which?", list("contentProperties", "81")), entry("ContentProperty", "81", value("name", "inline-marker-ref"), value("stringValue", "aa")),
		about("80", "25", "inline-comment", "true"), about("82", "25", "inline-original-selection", "the pads"), about("83", "25", "status", "reopened"), about("84", "25", "status-lastmodifier", "u2"),
		said("26", "These", ref("parent", "25"), ref("creator", "u2")),
		said("27", "Gone", ref("creator", "u2")), about("85", "27", "inline-marker-ref", "bb"), about("86", "27", "inline-original-selection", "the discs"), about("87", "27", "status", "dangling"),
		said("28", "Done"), about("88", "28", "inline-marker-ref", "cc"), about("89", "28", "status", "resolved"),
		said("29", "Bin", value("contentStatus", "deleted")), about("90", "10", "emoji-title", "x"))
	equal(t, "other properties are counted", e.Others, "map[ContentProperty:1]")
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "comments", rows(t, db, `SELECT concat_ws(' ', c.document #>> '{content,0,content,0,text}', '<', p.document #>> '{content,0,content,0,text}', '<', o.document #>> '{content,0,content,0,text}', u.name, c.version, to_char(c.created_at, 'YYYY-MM'), to_char(c.modified_at, 'YYYY-MM'))
		FROM comments c JOIN users u ON u.id = c.author_id LEFT JOIN comments p ON p.id = c.parent_id LEFT JOIN comments o ON o.id = c.root_id WHERE NOT c.inline ORDER BY c.id`),
		strings.Join([]string{"Lost < < mei 1 2024-12 2024-12", "Round < < mei 1 2024-12 2024-12", "One < < mei 2 2024-12 2025-04", "And round < Round < Round mei 1 2024-12 2024-12", "Two < One < One mei 1 2024-12 2024-12", "Three < Two < One mei 1 2024-12 2024-12"}, "\n"))
	equal(t, "on the text", rows(t, db, `SELECT concat_ws(' ', c.document #>> '{content,0,content,0,text}', coalesce(c.marker, '-'), c.selection, c.anchored, c.resolution, r.name) FROM comments c LEFT JOIN users r ON r.id = c.resolver_id WHERE c.inline ORDER BY c.id`),
		"Which? aa the pads t reopened kim\nGone bb the discs f open\nDone cc  f resolved\nThese -  t open")
	for _, want := range []string{"0 files and 10 comments", "1  Comments on a text that isn't on the page any more."} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	equal(t, "notes", notes(e), `2 Replies to a comment that isn't in the export. They stand by themselves. ["Home" "Home"]`)
}

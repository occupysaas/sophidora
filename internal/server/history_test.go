package server

import (
	"fmt"
	"strings"
	"testing"
)

const paragraph = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%q}]}]}`

// save publishes a page with one paragraph.
func (c *client) save(status int, page string, basedOn int, title, text string) reply {
	c.site.t.Helper()
	return c.want(status, "PUT", ownPages+page+"/document", fmt.Sprintf(`{"basedOn":%d,"title":%q,"document":%s,"message":"Note"}`, basedOn, title, fmt.Sprintf(paragraph, text)))
}

func TestVersions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	space := mei.addSpace("WORK", "Home")
	id := mei.addPage(space, "", "Brakes")
	ada.save(200, id, 1, "Discs", "Second")
	mei.save(200, id, 2, "Discs", "Third")
	versions := pagesPath + "/" + id + "/versions"

	all := mei.want(200, "GET", versions+"?body-format=storage", "")
	equal(t, "newest first", all.column("number"), "3 2 1")
	equal(t, "who", all.column("authorId"), s.mei+" "+s.ada+" "+s.mei)
	equal(t, "note", all.at("results", 1, "message"), "Note")
	equal(t, "title", all.at("results", 2, "page", "title"), "Brakes")
	equal(t, "text", all.at("results", 1, "page", "body", "storage", "value"), "<p>Second</p>")
	equal(t, "text only if asked for", len(mei.want(200, "GET", versions, "").at("results", 0, "page", "body").(map[string]any)), 0)
	for sort, want := range map[string]string{"modified-date": "1 2 3", "-modified-date": "3 2 1"} {
		first := mei.want(200, "GET", versions+"?limit=2&sort="+sort, "")
		second := mei.want(200, "GET", first.at("_links", "next").(string), "")
		equal(t, sort, first.column("number")+" "+second.column("number"), want)
	}
	mei.want(400, "GET", versions+"?sort=title", "")
	mei.want(404, "GET", pagesPath+"/999/versions", "")

	middle := mei.want(200, "GET", versions+"/2", "")
	equal(t, "before", middle.at("prevVersion"), 1.0)
	equal(t, "after", middle.at("nextVersion"), 3.0)
	equal(t, "before the first", mei.want(200, "GET", versions+"/1", "").at("prevVersion"), nil)
	equal(t, "after the last", mei.want(200, "GET", versions+"/3", "").at("nextVersion"), nil)
	mei.want(404, "GET", versions+"/4", "")
	mei.want(400, "GET", versions+"/0", "")
	mei.want(400, "GET", versions+"/x", "")

	own := ownPages + id + "/versions/"
	equal(t, "old document", mei.want(200, "GET", own+"2/document", "").at("document", "content", 0, "content", 0, "text"), "Second")
	mei.want(404, "GET", own+"4/document", "")

	restored := ada.want(200, "POST", own+"1/restore", "")
	equal(t, "number", restored.at("version", "number"), 4.0)
	equal(t, "note", restored.at("version", "message"), "Restored version 1")
	equal(t, "title", restored.at("title"), "Brakes")
	equal(t, "text", mei.storage(id), "<p>Text</p>")
	equal(t, "history stays", mei.want(200, "GET", versions, "").column("number"), "4 3 2 1")
	equal(t, "restoring the newest does nothing", ada.want(200, "POST", own+"4/restore", "").at("version", "number"), 4.0)
	mei.want(404, "POST", own+"9/restore", "")

	// The old title belongs to another page now.
	mei.addPage(space, "", "Discs")
	kept := mei.want(200, "POST", own+"2/restore", "")
	equal(t, "title", kept.at("title"), "Brakes")
	equal(t, "text", mei.storage(id), "<p>Second</p>")

	mei.want(204, "DELETE", pagesPath+"/"+id, "")
	mei.want(400, "POST", own+"1/restore", "")
	mei.want(200, "GET", versions, "")
}

func TestDrafts(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	space := mei.addSpace("WORK", "Home")
	id := mei.addPage(space, "", "Brakes")
	path := ownPages + id + "/draft"
	draft := func(basedOn int, title, text string) string {
		return fmt.Sprintf(`{"basedOn":%d,"title":%q,"document":%s}`, basedOn, title, fmt.Sprintf(paragraph, text))
	}
	mei.want(404, "GET", path, "")
	saved := mei.want(200, "PUT", path, draft(1, "", "Mine"))
	equal(t, "title can be empty", saved.at("title"), "")
	mei.want(200, "PUT", path, draft(1, "Pads", "Mine, longer"))
	if mei.want(200, "GET", ownPages+id+"/document", "").at("draftSavedAt") == nil {
		t.Error("the page doesn't say that she has a draft")
	}
	equal(t, "his page says nothing about it", ada.want(200, "GET", ownPages+id+"/document", "").at("draftSavedAt"), nil)

	// Nobody else sees it, not even an administrator, and it is no version.
	ada.want(404, "GET", path, "")
	equal(t, "published text", ada.storage(id), "<p>Text</p>")
	ada.want(200, "PUT", path, draft(1, "Ada", "Hers"))

	// Someone else publishes first. Mei is told, and both texts are still there.
	ada.save(200, id, 1, "Brakes", "Published")
	ada.want(404, "GET", path, "")
	mei.save(409, id, 1, "Pads", "Mine, longer")
	kept := s.signIn("mei@example.com").want(200, "GET", path, "")
	equal(t, "her draft", kept.at("document", "content", 0, "content", 0, "text"), "Mine, longer")
	equal(t, "based on", kept.at("basedOn"), 1.0)
	mei.want(200, "PUT", path, draft(1, "Pads", "Still writing"))
	mei.save(200, id, 2, "Pads", "Both")
	mei.want(404, "GET", path, "")

	mei.want(200, "PUT", path, draft(3, "x", "x"))
	mei.want(204, "DELETE", path, "")
	mei.want(204, "DELETE", path, "")
	mei.want(404, "GET", path, "")

	mei.want(400, "PUT", path, draft(9, "x", "x"))
	mei.want(400, "PUT", path, draft(0, "x", "x"))
	mei.want(400, "PUT", path, draft(1, strings.Repeat("a", 256), "x"))
	mei.want(400, "PUT", path, `{"basedOn":1,"title":"x","document":{"type":"doc","content":[{"type":"script"}]}}`)
	mei.want(404, "PUT", ownPages+"999/draft", draft(1, "x", "x"))
	mei.want(404, "DELETE", ownPages+"999/draft", "")
	mei.want(204, "DELETE", pagesPath+"/"+id, "")
	mei.want(400, "PUT", path, draft(1, "x", "x"))

	for _, o := range [][2]string{{"GET", path}, {"PUT", path}, {"DELETE", path}, {"GET", pagesPath + "/" + id + "/versions"}, {"GET", pagesPath + "/" + id + "/versions/1"},
		{"GET", ownPages + id + "/versions/1/document"}, {"POST", ownPages + id + "/versions/1/restore"}} {
		s.anonymous().want(401, o[0], o[1], "{}")
	}
}

// Imported pages can lack numbers, and their authors have no address.
func TestImportedHistory(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	space := ada.addSpace("WORK", "Workshop")
	id := ada.addPage(space, "", "Plan")
	var author string
	if err := s.db.QueryRow(t.Context(), "INSERT INTO users (name, active) VALUES ('Mei from before', false) RETURNING replace(id::text, '-', '')").Scan(&author); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(t.Context(), `INSERT INTO page_versions (page_id, number, title, document, author_id) SELECT $1, n, 'Plan', '{"type":"doc"}', $2 FROM unnest(ARRAY[4, 9]) n`, id, author); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(t.Context(), "UPDATE pages SET version = 9 WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	middle := ada.want(200, "GET", pagesPath+"/"+id+"/versions/4", "")
	equal(t, "around it", fmt.Sprint(middle.at("prevVersion"), " ", middle.at("nextVersion")), "1 9")
	ada.want(404, "GET", pagesPath+"/"+id+"/versions/5", "")
	ada.want(404, "POST", ownPages+id+"/versions/5/restore", "")
	equal(t, "restored", ada.want(200, "POST", ownPages+id+"/versions/4/restore", "").at("version", "number"), 10.0)
	account := ada.want(200, "POST", "/wiki/api/v2/users-bulk", `{"accountIds":["`+author+`"]}`)
	equal(t, "name", account.at("results", 0, "displayName"), "Mei from before")
	equal(t, "account", account.at("results", 0, "accountStatus"), "inactive")
}

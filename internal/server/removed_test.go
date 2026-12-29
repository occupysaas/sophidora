package server

import (
	"fmt"
	"strings"
	"testing"
)

// gone lists the trash or the archive of a space, each with how many pages below went too.
func (c *client) gone(space, status string) string {
	c.site.t.Helper()
	var all []string
	for _, r := range c.want(200, "GET", ownSpaces+space+"/removed?status="+status, "").at("results").([]any) {
		r := r.(map[string]any)
		all = append(all, fmt.Sprintf("%v+%v", r["title"], r["below"]))
	}
	return strings.Join(all, " ")
}

func (c *client) remove(page, to string, below bool) {
	c.site.t.Helper()
	c.want(204, "POST", ownPages+page+"/remove", fmt.Sprintf(`{"to":%q,"below":%t}`, to, below))
}

func TestTrashAndArchive(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	space := mei.addSpace("WORK", "Workshop")
	home := mei.home(space)
	a := mei.addPage(space, "", "A")
	b := mei.addPage(space, a, "B")
	c := mei.addPage(space, b, "C")
	d := mei.addPage(space, a, "D")
	outline := func(want string) {
		t.Helper()
		equal(t, "tree", mei.outline(space, home), want)
	}
	outline("A(B(C) D)")
	back := func(page string) string {
		t.Helper()
		return mei.want(200, "POST", ownPages+page+"/bring-back", "").at("title").(string)
	}

	// Together and back, except what was in the trash before.
	mei.remove(d, "trashed", false)
	mei.remove(a, "trashed", true)
	outline("")
	equal(t, "trash", mei.gone(space, "trashed"), "A+2 D+0")
	equal(t, "who", mei.want(200, "GET", ownSpaces+space+"/removed", "").at("results", 0, "removedBy"), strings.ReplaceAll(s.mei, "-", ""))
	equal(t, "part", mei.want(200, "GET", ownSpaces+space+"/removed?limit=1", "").column("title"), "A")
	next := mei.want(200, "GET", ownSpaces+space+"/removed?limit=1", "").at("_links", "next").(string)
	equal(t, "next part", mei.want(200, "GET", next, "").column("title"), "D")
	back(a)
	outline("A(B(C))")
	back(d)
	outline("A(B(C) D)")
	mei.want(400, "POST", ownPages+d+"/bring-back", "")

	// One from the middle goes to the nearest page that is there.
	mei.remove(a, "archived", true)
	equal(t, "archive", mei.gone(space, "archived"), "A+3")
	back(c)
	outline("C")
	mei.remove(a, "trashed", false) // takes what is archived below it
	equal(t, "trash", mei.gone(space, "trashed"), "A+2")
	back(a)
	equal(t, "archived again", mei.gone(space, "archived"), "A+2")
	back(a)
	outline("A(B D) C")

	// A title that someone took meanwhile.
	mei.remove(b, "trashed", false)
	mei.addPage(space, "", "B")
	equal(t, "another title", back(b), "B (2)")
	equal(t, "as a version", mei.want(200, "GET", pagesPath+"/"+b, "").at("version", "number"), 2.0)

	// Nothing changes on an archived page, but it is read, linked and found on request.
	link := mei.writes(space, "Links", toPage("", "D"))
	mei.remove(d, "archived", false)
	document := mei.want(200, "GET", ownPages+d+"/document", "")
	equal(t, "rights", fmt.Sprint(document.at("canEdit"), document.at("canComment"), document.at("canBringBack")), "false false true")
	mei.want(400, "PUT", pagesPath+"/"+d+"/title", `{"status":"current","title":"X"}`)
	mei.want(400, "PUT", ownPages+d+"/draft", `{"basedOn":1,"title":"x","document":{"type":"doc"}}`)
	mei.want(400, "POST", ownPages+d+"/comments", `{"kind":"footer","document":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}}`)
	mei.upload(400, d, "a.txt", "x", "")
	mei.want(400, "POST", ownPages+d+"/remove", `{"to":"archived"}`)
	equal(t, "link", mei.leads(link), "D "+d)

	// The home page can't go, also not with a page above it.
	mei.want(400, "POST", ownPages+home+"/remove", `{"to":"archived","below":true}`)
	mei.want(400, "POST", ownPages+a+"/remove", `{"to":"nowhere"}`)

	// For good, by whoever owns all of it.
	below := ada.addPage(space, a, "Ada's")
	mei.remove(a, "trashed", true)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	other := s.signIn("kim@example.com")
	mei.allow(space, "person", kim, "view", "delete")
	other.want(403, "DELETE", ownPages+a+"/removed", "")
	mei.want(204, "DELETE", ownPages+a+"/removed", "")
	mei.want(404, "GET", pagesPath+"/"+below, "")
	mei.want(400, "DELETE", ownPages+c+"/removed", "")
}

func TestRemovedPagesStayHidden(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := mei.addSpace("WORK", "Workshop")
	secret := mei.addPage(space, "", "Secret")
	below := mei.addPage(space, secret, "Below")
	early := mei.addPage(space, secret, "Early")
	mei.restrict(secret, "view")

	mei.remove(early, "trashed", false)
	mei.remove(secret, "trashed", true)
	equal(t, "others see nothing", other.gone(space, "trashed"), "")
	// Alone they would be open to everyone.
	mei.want(400, "POST", ownPages+below+"/bring-back", "")
	mei.want(400, "POST", ownPages+early+"/bring-back", "")
	mei.want(204, "DELETE", ownPages+secret+"/removed", "")
	equal(t, "the rest", mei.gone(space, "trashed"), "Early+0")
	other.want(404, "GET", pagesPath+"/"+early, "")
	mei.want(200, "POST", ownPages+early+"/bring-back", "")
	other.want(404, "GET", pagesPath+"/"+early, "")

	// Someone can't take away what they don't see or can't edit.
	top := other.addPage(space, "", "Top")
	hidden := mei.addPage(space, top, "Hidden")
	mei.restrict(hidden, "view")
	other.want(403, "POST", ownPages+top+"/remove", `{"to":"trashed","below":true}`)
	other.remove(top, "trashed", false)
	other.want(404, "GET", pagesPath+"/"+hidden, "")
}

// Two pages with one title can go to the trash together, if one was archived before.
func TestSameTitleBroughtBack(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	space := mei.addSpace("WORK", "Workshop")
	home := mei.home(space)
	a := mei.addPage(space, "", "A")
	mei.remove(mei.addPage(space, a, "X"), "archived", false)
	mei.addPage(space, a, "X")
	mei.remove(a, "archived", true)
	mei.remove(a, "trashed", true)
	mei.want(200, "POST", ownPages+a+"/bring-back", "")
	equal(t, "archive", mei.gone(space, "archived"), "A+2")
	mei.want(200, "POST", ownPages+a+"/bring-back", "")
	equal(t, "tree", mei.outline(space, home), "A(X X (2))")
}

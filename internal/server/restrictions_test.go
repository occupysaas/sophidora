package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// restrict limits a page. Each of who is a person's id, with "+" in front if
// they may edit.
func (c *client) restrict(page, restriction string, who ...string) {
	c.site.t.Helper()
	entries := []map[string]any{}
	for _, id := range who {
		id, edit := strings.CutPrefix(id, "+")
		entries = append(entries, map[string]any{"kind": "person", "id": id, "canEdit": edit})
	}
	data, _ := json.Marshal(map[string]any{"restriction": restriction, "entries": entries})
	c.want(200, "PUT", ownPages+page+"/restrictions", string(data))
}

// Whoever may not see a page gets the same answers as for one that doesn't exist,
// also if a page above it is the reason, and whatever they may do in the space.
func TestEveryOperationChecksRestrictions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	owner, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := owner.addSpace("WORK", "Workshop")
	above := owner.addPage(space, "", "Above")
	page := owner.addPage(space, above, "One")
	owner.upload(201, page, "a.txt", "Text", "")
	owner.want(200, "POST", pagesPath+"/"+page+"/properties", `{"key":"first","value":1}`)
	for _, r := range requests(space, page, owner.home(space)) {
		if !strings.Contains(r.path, "/pages/"+page) && !strings.Contains(r.path, "/content/"+page) {
			continue
		}
		missing := strings.NewReplacer("/pages/"+page, "/pages/999", "/content/"+page, "/content/999", `"id":"`+page, `"id":"999`)
		hidden := func(why string) {
			t.Helper()
			refused := other.want(404, r.method, r.path, r.body)
			equal(t, r.operation+why, fmt.Sprint(refused.body), fmt.Sprint(other.want(404, r.method, missing.Replace(r.path), missing.Replace(r.body)).body))
		}
		owner.restrict(above, "view")
		hidden(" below a hidden page")
		owner.allow(space, "everyone", "", "view")
		hidden(" without other rights")
		owner.allow(space, "everyone", "", "view", "create", "edit", "delete", "comment")
		owner.restrict(above, "none")
		owner.restrict(page, "view")
		hidden(" on a hidden page")
		// Whoever may see it, or only not edit it, can't change it.
		if r.right == "edit" || r.right == "delete" {
			owner.restrict(page, "view", kim)
			other.want(403, r.method, r.path, r.body)
			owner.restrict(page, "edit")
			other.want(403, r.method, r.path, r.body)
		}
		if r.operation == "getDraft" { // Theirs, from when they still could.
			owner.restrict(page, "none")
			other.want(200, "PUT", ownPages+page+"/draft", `{"basedOn":1,"title":"x","document":{"type":"doc"}}`)
		}
		owner.restrict(page, "view", "+"+kim)
		if r.method == "GET" {
			other.want(200, r.method, r.path, r.body)
		}
		owner.restrict(page, "none")
	}
}

func TestHiddenPagesInLists(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, other := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := mei.addSpace("WORK", "Workshop")
	home := mei.home(space)
	a := mei.addPage(space, "", "A")
	b := mei.addPage(space, a, "B")
	mei.addPage(space, b, "C")
	d := mei.addPage(space, "", "D")
	mei.restrict(b, "view")

	equal(t, "tree for Mei", mei.outline(space, ""), "Workshop(A(B(C)) D)")
	equal(t, "tree for an administrator", ada.outline(space, ""), "Workshop(A(B(C)) D)")
	equal(t, "tree for Kim", other.outline(space, ""), "Workshop(A D)")
	equal(t, "below a hidden page", other.want(200, "GET", ownSpaces+space+"/tree?parentId="+b, "").column("title"), "")
	equal(t, "children", other.want(200, "GET", pagesPath+"/"+a+"/direct-children", "").column("title"), "")
	for _, path := range []string{pagesPath + "?sort=title", spacesPath + "/" + space + "/pages?sort=title", pagesPath + "?sort=title&limit=3"} {
		equal(t, path, other.want(200, "GET", path, "").column("title"), "A D Workshop")
	}
	equal(t, "by title", other.want(200, "GET", pagesPath+"?title=C", "").column("id"), "")
	equal(t, "by id", other.want(200, "GET", pagesPath+"?id="+b, "").column("id"), "")

	// Nothing goes next to or below a page that one can't see, or copies it.
	other.want(400, "POST", pagesPath, `{"spaceId":"`+space+`","title":"x","parentId":"`+b+`"}`)
	other.move(400, d, b, "")
	other.move(400, d, a, b)
	other.want(400, "POST", ownPages+d+"/copy", `{"parentId":"`+b+`","title":"x"}`)
	copied := other.want(201, "POST", ownPages+a+"/copy", `{"parentId":"`+home+`","title":"Copy","withChildren":true}`).at("id").(string)
	equal(t, "copy without the hidden ones", mei.outline(space, copied), "")

	// Both of two restrictions count.
	c := mei.addPage(space, b, "E")
	mei.restrict(b, "view", kim)
	mei.restrict(c, "view", s.ada)
	equal(t, "one is not enough", other.outline(space, a), "B(C)")
	mei.restrict(c, "view", kim)
	equal(t, "both", other.outline(space, a), "B(C E)")
}

func TestRestrictions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, other := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := ada.addSpace("WORK", "Workshop")
	page := mei.addPage(space, "", "Plan")
	below := mei.addPage(space, page, "Below")
	path := ownPages + page + "/restrictions"
	restriction := func(c *client, page string) string {
		doc := c.want(200, "GET", ownPages+page+"/document", "")
		return fmt.Sprint(doc.at("restriction"), " ", doc.at("canEdit"), doc.at("canCreate"), doc.at("canDelete"))
	}
	equal(t, "at first", restriction(other, page), "none true true true")
	mei.restrict(page, "edit", kim)
	equal(t, "listed to edit", restriction(other, page), "edit true true true")
	mei.restrict(page, "edit")
	equal(t, "only the owner edits", restriction(other, page), "edit false true false")
	equal(t, "editing isn't passed down", restriction(other, below), "none true true true")
	mei.restrict(page, "view", kim)
	equal(t, "sees it", restriction(other, page), "view false true false")
	equal(t, "seeing is passed down", restriction(other, below), "view true true true")
	equal(t, "why", other.want(200, "GET", ownPages+below+"/restrictions", "").at("hiddenBy", 0, "title"), "Plan")

	// A group in the list, which is deleted later.
	group := ada.want(201, "POST", groupsPath, `{"name":"Mechanics"}`).at("id").(string)
	ada.want(204, "PUT", groupsPath+"/"+group+"/members/"+kim, "")
	got := mei.want(200, "PUT", path, `{"restriction":"view","entries":[{"kind":"group","id":"`+group+`","canEdit":true}]}`)
	equal(t, "answer", fmt.Sprint(got.body), "map[entries:[map[canEdit:true id:"+group+" kind:group name:Mechanics]] hiddenBy:[] restriction:view]")
	equal(t, "by the group", restriction(other, page), "view true true true")

	// Whoever may edit may change the list, but not shut themselves out.
	other.want(400, "PUT", path, `{"restriction":"view","entries":[]}`)
	other.want(400, "PUT", path, `{"restriction":"view","entries":[{"kind":"person","id":"`+kim+`","canEdit":false}]}`)
	equal(t, "nothing changed", restriction(other, page), "view true true true")
	ada.want(204, "DELETE", groupsPath+"/"+group, "")
	other.want(404, "GET", path, "")
	equal(t, "an administrator", restriction(ada, page), "view true true true")

	for body, field := range map[string]string{
		`{"restriction":"all","entries":[]}`:                                           "restriction",
		`{"restriction":"none","entries":[{"kind":"person","id":"` + kim + `"}]}`:      "entries",
		`{"restriction":"view","entries":[{"kind":"person","id":"x"}]}`:                "entries",
		`{"restriction":"view","entries":[{"kind":"group","id":"` + group + `"}]}`:     "entries",
		`{"restriction":"view","entries":[{"kind":"everyone","id":""}]}`:               "entries",
		`{"restriction":"view","entries":[` + strings.Repeat(`{},`, maxTried) + `{}]}`: "entries",
	} {
		if mei.want(400, "PUT", path, body).at("error", "fields", field) == nil {
			t.Errorf("%.80s: no message for %s", body, field)
		}
	}
}

const maxTried = 100

// Pages below one that is deleted move up, which must not open them.
func TestDeletingARestrictedPage(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := mei.addSpace("WORK", "Workshop")
	page := mei.addPage(space, "", "Plan")
	below := mei.addPage(space, page, "Below")
	mei.restrict(page, "view")
	mei.want(400, "DELETE", pagesPath+"/"+page, "")
	mei.want(204, "DELETE", pagesPath+"/"+below, "")
	mei.want(204, "DELETE", pagesPath+"/"+page, "")
	mei.want(204, "DELETE", pagesPath+"/"+page+"?purge=true", "")
	equal(t, "in the trash", other.want(200, "GET", pagesPath+"?status=trashed", "").column("title"), "")
	other.want(404, "GET", pagesPath+"/"+below, "")
	equal(t, "for its owner", mei.want(200, "GET", pagesPath+"?status=trashed", "").column("title"), "Below")
}

func TestCopyKeepsRestrictions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	s.addUser("noor@example.com", "Noor Amin", false)
	mei, other, third := s.signIn("mei@example.com"), s.signIn("kim@example.com"), s.signIn("noor@example.com")
	space := mei.addSpace("WORK", "Workshop")
	page := mei.addPage(space, "", "Plan")
	mei.restrict(page, "view", kim)
	made := other.want(201, "POST", ownPages+page+"/copy", `{"parentId":null,"title":"Copy"}`).at("id").(string)
	third.want(404, "GET", pagesPath+"/"+made, "")
	equal(t, "list", other.want(200, "GET", ownPages+made+"/restrictions", "").at("entries", 0, "id"), kim)
}

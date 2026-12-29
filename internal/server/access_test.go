package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

const groupsPath = "/api/sophidora/1/groups"

func private(c *client, key string) string {
	c.site.t.Helper()
	return c.want(201, "POST", spacesPath, fmt.Sprintf(`{"key":%q,"name":%q,"createPrivateSpace":true}`, key, key)).at("id").(string)
}

func (c *client) allow(space, kind, id string, rights ...string) {
	c.site.t.Helper()
	body := map[string]any{"kind": kind, "allows": append([]string{}, rights...)}
	if id != "" {
		body["id"] = id
	}
	data, _ := json.Marshal(body)
	c.want(204, "PUT", ownSpaces+space+"/permissions", string(data))
}

func rightsOf(c *client, space string) string {
	c.site.t.Helper()
	return strings.Trim(fmt.Sprint(c.want(200, "GET", ownSpaces+space+"/rights", "").at("rights")), "[]")
}

// request is a call that would work for someone with the right, on the page 2
// of the space 1, whose home page is page 1.
type request struct{ operation, right, method, path, body string }

func requests(space, page, home string) []request {
	const v2, own = "/wiki/api/v2", "/api/sophidora/1"
	doc := `{"type":"doc","content":[{"type":"paragraph"}]}`
	words := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello"}]}]}`
	p, o, c := v2+"/pages/"+page, own+"/pages/"+page, "/wiki/rest/api/content/"+page
	return []request{
		{"getSpace", "view", "GET", v2 + "/spaces/" + space, ""},
		{"getSpaceRights", "view", "GET", own + "/spaces/" + space + "/rights", ""},
		{"getTree", "view", "GET", own + "/spaces/" + space + "/tree", ""},
		{"getSpacePages", "view", "GET", v2 + "/spaces/" + space + "/pages", ""},
		{"getPage", "view", "GET", p + "?body-format=storage", ""},
		{"getPage", "view", "GET", p + "?version=1", ""},
		{"getPageChildren", "view", "GET", p + "/direct-children", ""},
		{"getPageAncestors", "view", "GET", p + "/ancestors", ""},
		{"getPageDocument", "view", "GET", o + "/document", ""},
		{"getPageVersions", "view", "GET", p + "/versions", ""},
		{"getPageVersion", "view", "GET", p + "/versions/1", ""},
		{"getVersionDocument", "view", "GET", o + "/versions/1/document", ""},
		{"deleteDraft", "view", "DELETE", o + "/draft", ""},
		{"saveDraft", "edit", "PUT", o + "/draft", `{"basedOn":1,"title":"x","document":` + doc + `}`},
		{"getDraft", "view", "GET", o + "/draft", ""},
		{"savePageDocument", "edit", "PUT", o + "/document", `{"basedOn":1,"title":"Two","document":` + doc + `}`},
		{"restoreVersion", "edit", "POST", o + "/versions/1/restore", ""},
		{"updatePage", "edit", "PUT", p, `{"id":"` + page + `","status":"current","title":"Three","body":{"representation":"storage","value":""},"version":{"number":4}}`},
		{"updatePageTitle", "edit", "PUT", p + "/title", `{"status":"current","title":"Four"}`},
		{"updateRestContent", "edit", "PUT", c, `{"id":"` + page + `","type":"page","title":"Five","body":{"storage":{"representation":"storage","value":"<p>Five</p>"}},"version":{"number":6}}`},
		{"getRestSpace", "view", "GET", "/wiki/rest/api/space/SECRET", ""},
		{"getRestSpaceContent", "view", "GET", "/wiki/rest/api/space/SECRET/content", ""},
		{"getRestContent", "view", "GET", c + "?expand=body.storage,version,space,ancestors,history", ""},
		{"getRestContentChildren", "view", "GET", c + "/child/page", ""},
		{"getRestContentAttachments", "view", "GET", c + "/child/attachment", ""},
		{"getRestContentLabels", "view", "GET", c + "/label", ""},
		{"getRestContentHistory", "view", "GET", c + "/history", ""},
		{"getRestContentVersions", "view", "GET", c + "/version", ""},
		{"getRestContentRestrictions", "view", "GET", c + "/restriction", ""},
		{"getRestContentRestrictionsByOperation", "view", "GET", c + "/restriction/byOperation", ""},
		{"movePage", "edit", "POST", o + "/move", `{"parentId":null,"after":null}`},
		{"changeLabels", "edit", "POST", o + "/labels", `{"add":["new"]}`},
		{"getPageRestrictions", "view", "GET", o + "/restrictions", ""},
		{"setPageRestrictions", "edit", "PUT", o + "/restrictions", `{"restriction":"none","entries":[]}`},
		{"uploadAttachment", "edit", "POST", o + "/attachments", form("a.txt", "Text", "")},
		{"getPageAttachments", "view", "GET", p + "/attachments", ""},
		{"getPageFile", "view", "GET", o + "/file?name=a.txt", ""},
		{"getPageLabels", "view", "GET", p + "/labels", ""},
		{"getPageDescendants", "view", "GET", p + "/descendants", ""},
		{"createPageProperty", "edit", "POST", p + "/properties", `{"key":"a","value":1}`},
		{"getPageProperties", "view", "GET", p + "/properties", ""},
		{"getPageProperty", "view", "GET", p + "/properties/1", ""},
		{"updatePageProperty", "edit", "PUT", p + "/properties/1", `{"key":"a","value":2,"version":{"number":2}}`},
		{"deletePageProperty", "edit", "DELETE", p + "/properties/1", ""},
		{"putPageFile", "edit", "PUT", c + "/child/attachment", form("a.txt", "Text", "")},
		{"addPageFile", "edit", "POST", c + "/child/attachment", form("b.txt", "Text", "")},
		{"updatePageFile", "edit", "POST", c + "/child/attachment/1/data", form("c.txt", "Text", "")},
		{"describePageFile", "edit", "PUT", c + "/child/attachment/1", `{"id":"1","type":"attachment","version":{"number":4}}`},
		{"addPageLabels", "edit", "POST", c + "/label", `{"prefix":"global","name":"a/b"}`},
		{"removePageLabel", "edit", "DELETE", c + "/label?name=a/b", ""},
		{"removePageLabelByPath", "edit", "DELETE", c + "/label/a", ""},
		{"createComment", "comment", "POST", o + "/comments", `{"kind":"footer","document":` + words + `}`},
		{"getCommentThreads", "view", "GET", o + "/comments", ""},
		{"getPageFooterComments", "view", "GET", p + "/footer-comments", ""},
		{"getPageInlineComments", "view", "GET", p + "/inline-comments", ""},
		{"copyPage", "create", "POST", o + "/copy", `{"parentId":"` + home + `","title":"Copy"}`},
		{"removePage", "delete", "POST", o + "/remove", `{"to":"archived","below":false}`},
		{"bringBackPage", "delete", "POST", o + "/bring-back", ""},
		{"deleteRestContent", "delete", "DELETE", c, ""},
		{"bringBackPage", "delete", "POST", o + "/bring-back", ""},
		{"deletePage", "delete", "DELETE", p, ""},
		{"getRemovedPages", "view", "GET", own + "/spaces/" + space + "/removed", ""},
		{"getPageWatch", "view", "GET", o + "/watch", ""},
		{"setPageWatch", "view", "PUT", o + "/watch", `{"watching":false}`},
		{"getSpaceWatch", "view", "GET", own + "/spaces/" + space + "/watch", ""},
		{"setSpaceWatch", "view", "PUT", own + "/spaces/" + space + "/watch", `{"watching":false}`},
		{"getLinksHere", "view", "GET", o + "/links-here", ""},
		{"getSpacePermissions", "administer", "GET", own + "/spaces/" + space + "/permissions", ""},
		{"setSpacePermission", "administer", "PUT", own + "/spaces/" + space + "/permissions", `{"kind":"everyone","allows":[]}`},
		{"updateSpace", "administer", "PUT", own + "/spaces/" + space, `{"name":"New"}`},
		{"purgeRemovedPages", "administer", "DELETE", o + "/removed", ""},
	}
}

// Whoever may not see a space gets the same answer as for one that doesn't
// exist. Whoever may see it, but not do this, is told so.
func TestEveryOperationChecksRights(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	owner, other, nobody := s.signIn("mei@example.com"), s.signIn("kim@example.com"), s.anonymous()
	space := private(owner, "SECRET")
	home := owner.want(200, "GET", spacesPath+"/"+space, "").at("homepageId").(string)
	page := owner.want(200, "POST", "/wiki/api/v2/pages", `{"spaceId":"`+space+`","title":"One"}`).at("id").(string)
	owner.upload(201, page, "a.txt", "Text", "")

	covered := map[string]bool{}
	for _, r := range requests(space, page, home) {
		covered[r.operation] = true
		nobody.want(401, r.method, r.path, r.body)
		refused := other.want(404, r.method, r.path, r.body)
		missing := strings.NewReplacer("/spaces/"+space, "/spaces/999", "/space/SECRET", "/space/MISSING", "/pages/"+page, "/pages/999", "/content/"+page, "/content/999", `"id":"`+page, `"id":"999`)
		equal(t, r.operation+" says no more than for a missing one", fmt.Sprint(refused.body), fmt.Sprint(other.want(404, r.method, missing.Replace(r.path), missing.Replace(r.body)).body))

		if r.right != "view" {
			// All rights but the one that it needs.
			var rights []string
			for _, right := range []string{"view", "create", "edit", "delete", "comment"} {
				if right != r.right {
					rights = append(rights, right)
				}
			}
			owner.allow(space, "person", kim, rights...)
			other.want(403, r.method, r.path, r.body)
		}
		owner.allow(space, "person", kim, "view", r.right)
		status := 200
		switch {
		case r.operation == "copyPage", r.operation == "uploadAttachment", r.operation == "createComment":
			status = 201
		case r.method == "DELETE", r.operation == "movePage", r.operation == "removePage", r.operation == "setSpacePermission":
			status = 204
		}
		other.want(status, r.method, r.path, r.body)
		owner.allow(space, "person", kim)
	}

	// A new operation on a space or page has to be added above.
	data, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			Planned     any    `json:"x-planned"`
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	for path, methods := range contract.Paths {
		for _, o := range methods {
			if o.Planned == nil && (strings.Contains(path, "/spaces/{id}") || strings.Contains(path, "/space/{spaceKey}") || strings.Contains(path, "/pages/{id}") || strings.Contains(path, "/content/{id}")) && o.OperationID != "downloadPageFile" && !covered[o.OperationID] {
				t.Errorf("%s isn't tested here", o.OperationID)
			}
		}
	}
}

func TestListsOnlyHaveWhatOneCanSee(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, kim := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	secret := private(mei, "SECRET")
	open := mei.addSpace("OPEN", "Open")
	home := mei.want(200, "GET", spacesPath+"/"+secret, "").at("homepageId").(string)

	for query, want := range map[string]string{"": "OPEN", "?keys=secret": "", "?ids=" + secret: "", "?ids=" + secret + "," + open: "OPEN"} {
		equal(t, "spaces"+query, kim.want(200, "GET", spacesPath+query, "").column("key"), want)
	}
	for query, want := range map[string]string{"": "Open", "?id=" + home: "", "?space-id=" + secret: "", "?title=SECRET": "", "?sort=-title&limit=1": "Open"} {
		equal(t, "pages"+query, kim.want(200, "GET", "/wiki/api/v2/pages"+query, "").column("title"), want)
	}
	equal(t, "an administrator sees all", ada.want(200, "GET", spacesPath, "").column("key"), "SECRET OPEN")
	kim.want(400, "POST", "/wiki/api/v2/pages", `{"spaceId":"`+secret+`","title":"x"}`)
	mei.allow(open, "everyone", "", "view")
	kim.want(403, "POST", "/wiki/api/v2/pages", `{"spaceId":"`+open+`","title":"x"}`)
	// An account that is switched off has no rights, whoever asks for it.
	s.exec("UPDATE users SET active = false")
	var left int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM users u, spaces_allowing(u.id, 'view')").Scan(&left); err != nil || left != 0 {
		t.Errorf("inactive people see %d spaces, %v", left, err)
	}
}

func TestPermissions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, kim := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	id := mei.addSpace("WORK", "Workshop")
	path := ownSpaces + id + "/permissions"
	equal(t, "at first", rightsOf(kim, id), "view create edit delete comment")
	equal(t, "of the owner", rightsOf(mei, id), "view create edit delete comment administer")
	equal(t, "of an administrator", rightsOf(ada, id), "view create edit delete comment administer")

	mei.allow(id, "person", kimID, "comment")
	mei.allow(id, "everyone", "")
	equal(t, "view comes with any other", rightsOf(kim, id), "view comment")
	list := mei.want(200, "GET", path, "")
	equal(t, "list", fmt.Sprint(list.at("results")), "[map[allows:[view comment] id:"+kimID+" kind:person name:Kim Lind]]")
	mei.allow(id, "person", kimID, "administer")
	equal(t, "all of them", rightsOf(kim, id), "view create edit delete comment administer")

	// Groups add to what a person may do.
	group := ada.want(201, "POST", groupsPath, `{"name":"Mechanics"}`).at("id").(string)
	mei.allow(id, "group", group, "edit")
	mei.allow(id, "person", kimID, "comment")
	equal(t, "not in the group", rightsOf(kim, id), "view comment")
	ada.want(204, "PUT", groupsPath+"/"+group+"/members/"+kimID, "")
	equal(t, "in the group", rightsOf(kim, id), "view edit comment")
	mei.allow(id, "person", kimID)
	equal(t, "by the group alone", rightsOf(kim, id), "view edit")
	equal(t, "parts", len(mei.want(200, "GET", path+"?limit=1", "").at("results").([]any)), 1)
	ada.want(204, "DELETE", groupsPath+"/"+group, "")
	kim.want(404, "GET", ownSpaces+id+"/rights", "")

	s.exec("UPDATE users SET active = false WHERE email = 'kim@example.com'")
	for body, field := range map[string]string{
		`{"kind":"robot","allows":[]}`:                             "kind",
		`{"kind":"everyone","id":"1","allows":["view"]}`:           "id",
		`{"kind":"person","allows":["view"]}`:                      "id",
		`{"kind":"person","id":"x","allows":["view"]}`:             "id",
		`{"kind":"person","id":"` + kimID + `","allows":["view"]}`: "id",
		`{"kind":"group","id":"` + group + `","allows":["view"]}`:  "id",
		`{"kind":"group","id":"x","allows":["view"]}`:              "id",
		`{"kind":"everyone","allows":["fly"]}`:                     "allows",
	} {
		if mei.want(400, "PUT", path, body).at("error", "fields", field) == nil {
			t.Errorf("%s: no message for %s", body, field)
		}
	}
}

func TestPermissionsInParts(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	id := mei.addSpace("WORK", "Workshop")
	for i := range 4 {
		mei.allow(id, "person", s.addUser(fmt.Sprintf("p%d@example.com", i), fmt.Sprintf("P%d", i), false), "view")
	}
	var names []string
	for next := ownSpaces + id + "/permissions?limit=2"; next != ""; {
		part := mei.want(200, "GET", next, "")
		names = append(names, part.column("name"))
		next, _ = part.at("_links").(map[string]any)["next"].(string)
	}
	equal(t, "names", strings.Join(names, "|"), " P0|P1 P2|P3")
}

// Someone who may edit must not get the right to delete for good that way.
func TestPageOwner(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	id := mei.addSpace("WORK", "Workshop")
	page := mei.want(200, "POST", "/wiki/api/v2/pages", `{"spaceId":"`+id+`","title":"One"}`).at("id").(string)
	path := "/wiki/api/v2/pages/" + page
	change := `{"id":"` + page + `","status":"current","title":"One","ownerId":"` + kimID + `","body":{"representation":"storage","value":""},"version":{"number":2}}`
	kim.want(403, "PUT", path, change)
	equal(t, "owner", mei.want(200, "PUT", path, change).at("ownerId"), kimID)
	doc := kim.want(200, "GET", "/api/sophidora/1/pages/"+page+"/document", "")
	equal(t, "what Kim may do", fmt.Sprintf("%v %v %v", doc.at("canEdit"), doc.at("canCreate"), doc.at("canDelete")), "true true true")
	mei.allow(id, "everyone", "", "view", "edit")
	doc = kim.want(200, "GET", "/api/sophidora/1/pages/"+page+"/document", "")
	equal(t, "what Kim may do now", fmt.Sprintf("%v %v %v", doc.at("canEdit"), doc.at("canCreate"), doc.at("canDelete")), "true false false")
	mei.want(204, "DELETE", path, "")
	kim.want(403, "DELETE", path+"?purge=true", "")
	mei.want(204, "DELETE", path+"?purge=true", "")
}

func TestGroups(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	ids := map[string]string{}
	for _, name := range []string{"Sales", "mechanics", "Accounts"} {
		ids[name] = ada.want(201, "POST", groupsPath, `{"name":" `+name+` "}`).at("id").(string)
	}
	equal(t, "for everyone", mei.want(200, "GET", groupsPath, "").column("name"), "Accounts mechanics Sales")
	equal(t, "part of a name", mei.want(200, "GET", groupsPath+"?query=CH", "").column("name"), "mechanics")
	first := mei.want(200, "GET", groupsPath+"?limit=2", "")
	equal(t, "the next part", mei.want(200, "GET", first.at("_links", "next").(string), "").column("name"), "Sales")

	one := groupsPath + "/" + ids["Sales"]
	for _, r := range [][3]string{{"POST", groupsPath, `{"name":"x"}`}, {"PUT", one, `{"name":"x"}`}, {"DELETE", one, ""}, {"GET", one + "/members", ""},
		{"PUT", one + "/members/" + s.mei, ""}, {"DELETE", one + "/members/" + s.mei, ""}} {
		mei.want(403, r[0], r[1], r[2])
		if r[1] != groupsPath {
			ada.want(404, r[0], strings.Replace(r[1], one, groupsPath+"/999", 1), r[2])
		}
	}
	ada.want(400, "POST", groupsPath, `{"name":"SALES"}`)
	ada.want(400, "PUT", one, `{"name":"Mechanics"}`)
	ada.want(400, "POST", groupsPath, `{"name":" "}`)
	equal(t, "new name", ada.want(200, "PUT", one, `{"name":"Shop"}`).at("name"), "Shop")

	for range 2 { // Adding someone twice is fine.
		ada.want(204, "PUT", one+"/members/"+s.mei, "")
	}
	ada.want(204, "PUT", one+"/members/"+s.ada, "")
	ada.want(400, "PUT", one+"/members/nobody", "")
	part := ada.want(200, "GET", one+"/members?limit=1", "")
	equal(t, "members", part.column("name"), "Ada Bello")
	equal(t, "the next member", ada.want(200, "GET", part.at("_links", "next").(string), "").column("id"), s.mei)
	ada.want(400, "GET", one+"/members?cursor=eyJzIjoibmFtZSJ9", "")
	ada.want(204, "DELETE", one+"/members/"+s.ada, "")
	equal(t, "without Ada", ada.want(200, "GET", one+"/members", "").column("name"), "Mei Tanaka")
}

package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestRestSpaces(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")

	created := mei.want(200, "POST", restPath+"/space", `{"key":"DOCS","name":"Documentation","description":{"plain":{"value":"Team docs","representation":"plain"}}}`)
	equal(t, "key", created.at("key"), "DOCS")
	equal(t, "name", created.at("name"), "Documentation")
	equal(t, "desc", created.at("description", "plain", "value"), "Team docs")
	equal(t, "homepage title", created.at("homepage", "title"), "Documentation")

	// Duplicate key (case-insensitive), bad key, bad representation, unknown field -> 400 RestError.
	for _, bad := range []string{
		`{"key":"docs","name":"Dup"}`,
		`{"key":"bad-key","name":"Bad"}`,
		`{"key":"OK2","name":"X","description":{"plain":{"value":"a","representation":"view"}}}`,
		`{"key":"OK3","name":"X","extra":true}`,
	} {
		r := mei.want(400, "POST", restPath+"/space", bad)
		equal(t, "v1 error code", fmt.Sprint(r.at("statusCode")), "400")
	}

	mei.addSpace("WORK", "Workshop")
	private(mei, "SECRET")

	// List spaces: Kim only sees open spaces, supports spaceKey filter and offset pagination.
	list := kim.want(200, "GET", restPath+"/space?expand=description.plain,homepage&limit=1", "")
	equal(t, "first page size", fmt.Sprint(list.at("size"), list.at("start"), list.at("limit")), "1 0 1")
	next := list.at("_links", "next").(string)
	page2 := kim.want(200, "GET", next, "")
	equal(t, "second page size", fmt.Sprint(page2.at("size"), page2.at("start")), "1 1")
	equal(t, "no third page", page2.at("_links", "next"), nil)

	filtered := kim.want(200, "GET", restPath+"/space?spaceKey=docs,secret", "")
	equal(t, "filtered key", filtered.column("key"), "DOCS")

	// Case-insensitive lookup, operations expand, and 404 on hidden space.
	one := kim.want(200, "GET", restPath+"/space/docs?expand=description.plain,homepage,operations", "")
	equal(t, "single key", one.at("key"), "DOCS")
	equal(t, "single desc", one.at("description", "plain", "value"), "Team docs")
	equal(t, "single home", one.at("homepage", "title"), "Documentation")
	equal(t, "operations present", len(one.at("operations").([]any)) >= 5, true)
	kim.want(404, "GET", restPath+"/space/SECRET", "")
	kim.want(404, "GET", restPath+"/space/SECRET/content", "")
	kim.want(400, "GET", restPath+"/space/docs?expand=unknown", "")

	// Space content respects depth and page restrictions.
	docsID := fmt.Sprintf("%.0f", created.at("id").(float64))
	homeID := created.at("homepage", "id").(string)
	child := mei.addPage(docsID, homeID, "Guide")
	hidden := mei.addPage(docsID, homeID, "Private Note")
	mei.restrict(hidden, "view")

	sc := kim.want(200, "GET", restPath+"/space/docs/content?expand=body.storage,version,space", "")
	equal(t, "visible space content", fmt.Sprint(sc.at("page", "size")), "2")
	rootOnly := kim.want(200, "GET", restPath+"/space/docs/content?depth=root", "")
	equal(t, "root only", fmt.Sprint(rootOnly.at("page", "size"), rootOnly.at("page", "results", 0, "id")), "1"+homeID)
	_ = child
}

func TestRestContentCRUD(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, kim := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	mei.addSpace("WORK", "Workshop")
	private(mei, "SECRET")

	// Create page via v1 POST /content (including metadata.properties as mark sends).
	p1 := mei.want(200, "POST", restPath+"/content", `{"type":"page","title":"Brakes","space":{"key":"work"},"metadata":{"properties":{"editor":{"value":"v2"}}},"body":{"storage":{"value":"<p>Check pads</p>","representation":"storage"}}}`)
	id1 := p1.at("id").(string)
	equal(t, "created title", p1.at("title"), "Brakes")
	equal(t, "created body", p1.at("body", "storage", "value"), "<p>Check pads</p>")
	equal(t, "created version", fmt.Sprint(p1.at("version", "number")), "1")
	equal(t, "created space", p1.at("space", "key"), "WORK")
	equal(t, "stored property", mei.want(200, "GET", v2Path+"/pages/"+id1+"/properties?key=editor", "").at("results", 0, "value"), "v2")

	// Create child page via ancestors.
	p2 := mei.want(200, "POST", restPath+"/content", `{"type":"page","title":"Discs","space":{"key":"WORK"},"ancestors":[{"id":"`+id1+`"}],"body":{"storage":{"value":"<p>Rotor</p>","representation":"storage"}}}`)
	id2 := p2.at("id").(string)
	equal(t, "child ancestors count", len(p2.at("ancestors").([]any)), 2) // homepage + Brakes

	// Strict 400 validation: unsupported type, representation, unknown field, hidden space.
	for _, bad := range []string{
		`{"type":"blogpost","title":"News","space":{"key":"WORK"}}`,
		`{"type":"page","title":"Wiki","space":{"key":"WORK"},"body":{"storage":{"value":"h1. hi","representation":"wiki"}}}`,
		`{"type":"page","title":"ADF","space":{"key":"WORK"},"body":{"representation":"atlas_doc_format","value":"{}"}}`,
		`{"type":"page","title":"Extra","space":{"key":"WORK"},"unknownField":1}`,
		`{"type":"page","title":"Brakes","space":{"key":"WORK"}}`,
	} {
		mei.want(400, "POST", restPath+"/content", bad)
	}
	kim.want(400, "POST", restPath+"/content", `{"type":"page","title":"Leak","space":{"key":"SECRET"}}`)

	// List content with filters, expand, pagination, and unsupported params.
	listed := mei.want(200, "GET", restPath+"/content?spaceKey=work&title=Brakes&expand=body.storage,version,space,ancestors,history,children.page,metadata.labels,restrictions.read,restrictions.update", "")
	equal(t, "found one", fmt.Sprint(listed.at("size"), listed.at("results", 0, "id")), "1"+id1)
	equal(t, "expanded body", listed.at("results", 0, "body", "storage", "value"), "<p>Check pads</p>")
	equal(t, "expanded children", fmt.Sprint(listed.at("results", 0, "children", "page", "results", 0, "id")), id2)
	mei.want(400, "GET", restPath+"/content?type=blogpost", "")
	mei.want(400, "GET", restPath+"/content?expand=body.view", "")
	mei.want(400, "GET", restPath+"/content?unknown=1", "")

	// Update page: version 2 succeeds; stale version 2 returns 409; mismatched id or cross-space returns 400.
	updated := mei.want(200, "PUT", restPage+id1, `{"id":"`+id1+`","type":"page","title":"Brakes v2","space":{"key":"WORK"},"body":{"storage":{"value":"<p>Updated pads</p>","representation":"storage"}},"version":{"number":2,"message":"New pads","minorEdit":true}}`)
	equal(t, "updated version", fmt.Sprint(updated.at("version", "number"), updated.at("version", "minorEdit")), "2 true")
	equal(t, "updated body", updated.at("body", "storage", "value"), "<p>Updated pads</p>")
	mei.want(409, "PUT", restPage+id1, `{"id":"`+id1+`","type":"page","title":"Stale","body":{"storage":{"value":"<p>x</p>","representation":"storage"}},"version":{"number":2}}`)
	mei.want(400, "PUT", restPage+id1, `{"id":"999","type":"page","title":"Wrong","body":{"storage":{"value":"<p>x</p>","representation":"storage"}},"version":{"number":3}}`)
	mei.want(400, "PUT", restPage+id1, `{"type":"page","title":"MoveSpace","space":{"key":"SECRET"},"body":{"storage":{"value":"<p>x</p>","representation":"storage"}},"version":{"number":3}}`)
	mei.want(400, "PUT", restPage+id1, `{"type":"page","title":"BadFmt","body":{"representation":"wiki","value":"x"},"version":{"number":3}}`)

	// Historical version lookup via GET /content/{id}?version=1.
	v1 := mei.want(200, "GET", restPage+id1+"?version=1&expand=body.storage,version", "")
	equal(t, "v1 title", v1.at("title"), "Brakes")
	equal(t, "v1 body", v1.at("body", "storage", "value"), "<p>Check pads</p>")
	mei.want(404, "GET", restPage+id1+"?version=99", "")
	mei.want(404, "GET", restPage+id1+"?status=trashed", "")

	// Delete moves to trash; status=trashed purges permanently (owner/admin only).
	mei.want(204, "DELETE", restPage+id2, "")
	mei.want(400, "DELETE", restPage+id2, "")
	mei.want(200, "GET", restPage+id2+"?status=trashed", "")
	kim.want(403, "DELETE", restPage+id2+"?status=trashed", "")
	ada.want(204, "DELETE", restPage+id2+"?status=trashed", "")
	mei.want(404, "GET", restPage+id2, "")
}

func TestRestContentSubresources(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, kim := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	parent := mei.addPage(work, "", "Parent")
	c1 := mei.addPage(work, parent, "Child A")
	c2 := mei.addPage(work, parent, "Child B")
	hiddenChild := mei.addPage(work, parent, "Hidden Child")
	mei.restrict(hiddenChild, "view")

	// Update parent so it has 2 versions with messages.
	mei.save(200, parent, 1, "Parent", "Second body")

	// Children list + pagination + restriction filtering.
	kids := kim.want(200, "GET", restPage+parent+"/child/page?limit=1", "")
	equal(t, "first child", fmt.Sprint(kids.at("size"), kids.at("results", 0, "id")), "1"+c1)
	kids2 := kim.want(200, "GET", kids.at("_links", "next").(string), "")
	equal(t, "second child", fmt.Sprint(kids2.at("size"), kids2.at("results", 0, "id")), "1"+c2)
	equal(t, "hidden child omitted", kids2.at("_links", "next"), nil)

	// Attachments list + filters + pagination.
	mei.upload(201, parent, "a.txt", "Alpha", "First")
	mei.upload(201, parent, "b.csv", "1,2", "Second")
	atts := kim.want(200, "GET", restPage+parent+"/child/attachment?limit=1", "")
	equal(t, "first att", fmt.Sprint(atts.at("size"), atts.at("results", 0, "title")), "1a.txt")
	atts2 := kim.want(200, "GET", atts.at("_links", "next").(string), "")
	equal(t, "second att", fmt.Sprint(atts2.at("size"), atts2.at("results", 0, "title")), "1b.csv")
	byName := kim.want(200, "GET", restPage+parent+"/child/attachment?filename=b.csv", "")
	equal(t, "filtered att", fmt.Sprint(byName.at("size"), byName.at("results", 0, "title")), "1b.csv")

	// Labels list + prefix filter + pagination.
	mei.want(200, "POST", restPage+parent+"/label", `[{"prefix":"global","name":"alpha"},{"prefix":"global","name":"beta"}]`)
	lbls := kim.want(200, "GET", restPage+parent+"/label?limit=1", "")
	equal(t, "first label", fmt.Sprint(lbls.at("size"), lbls.at("results", 0, "name")), "1alpha")
	lbls2 := kim.want(200, "GET", lbls.at("_links", "next").(string), "")
	equal(t, "second label", fmt.Sprint(lbls2.at("size"), lbls2.at("results", 0, "name")), "1beta")
	equal(t, "non-global empty", fmt.Sprint(kim.want(200, "GET", restPage+parent+"/label?prefix=my", "").at("size")), "0")

	// History & versions + Decision 14 email redaction.
	histKim := kim.want(200, "GET", restPage+parent+"/history?expand=lastUpdated,previousVersion", "")
	equal(t, "history latest", histKim.at("latest"), true)
	equal(t, "history redacts email for non-admin", histKim.at("createdBy", "email"), "")
	equal(t, "history lastUpdated num", fmt.Sprint(histKim.at("lastUpdated", "number")), "2")
	equal(t, "history prev num", fmt.Sprint(histKim.at("previousVersion", "number")), "1")
	histAda := ada.want(200, "GET", restPage+parent+"/history", "")
	equal(t, "history shows email to admin", histAda.at("createdBy", "email"), "mei@example.com")

	vers := kim.want(200, "GET", restPage+parent+"/version?limit=1", "")
	equal(t, "newest version first", fmt.Sprint(vers.at("results", 0, "number")), "2")
	equal(t, "version redacts email", vers.at("results", 0, "by", "email"), "")
	vers2 := kim.want(200, "GET", vers.at("_links", "next").(string), "")
	equal(t, "older version next", fmt.Sprint(vers2.at("results", 0, "number")), "1")

	// Restrictions: view restriction with user + group, and edit-only vs view-only split.
	grp := ada.want(201, "POST", groupsPath, `{"name":"Ops"}`).at("id").(string)
	mei.want(200, "PUT", ownPages+parent+"/restrictions", `{"restriction":"view","entries":[{"kind":"person","id":"`+s.mei+`","canEdit":true},{"kind":"person","id":"`+kimID+`","canEdit":false},{"kind":"group","id":"`+grp+`","canEdit":true}]}`)

	byOp := kim.want(200, "GET", restPage+parent+"/restriction/byOperation?expand=read.restrictions.user,update.restrictions.group", "")
	equal(t, "read users count", fmt.Sprint(byOp.at("read", "restrictions", "user", "size")), "2")
	equal(t, "read groups count", fmt.Sprint(byOp.at("read", "restrictions", "group", "size")), "1")
	equal(t, "update users count", fmt.Sprint(byOp.at("update", "restrictions", "user", "size")), "1")
	equal(t, "update groups count", fmt.Sprint(byOp.at("update", "restrictions", "group", "size")), "1")
	// Kim sees own email, not Mei's.
	equal(t, "restriction redacts other email", byOp.at("update", "restrictions", "user", "results", 0, "email"), "")

	rList := kim.want(200, "GET", restPage+parent+"/restriction?limit=1", "")
	equal(t, "first op", rList.at("results", 0, "operation"), "read")
	rList2 := kim.want(200, "GET", rList.at("_links", "next").(string), "")
	equal(t, "second op", rList2.at("results", 0, "operation"), "update")
}

func TestRestBearerAndAccess(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")

	// Issue Bearer PAT for Mei and Kim.
	meiTok := mei.want(201, "POST", tokensPath, `{"name":"dc-mei"}`).at("token").(string)
	kimTok := kim.want(201, "POST", tokensPath, `{"name":"dc-kim"}`).at("token").(string)

	meiBearer := s.anonymous()
	meiBearer.header.Set("Authorization", "Bearer "+meiTok)
	kimBearer := s.anonymous()
	kimBearer.header.Set("Authorization", "Bearer "+kimTok)

	// Invalid Bearer token gets 401 RestError.
	badBearer := s.anonymous()
	badBearer.header.Set("Authorization", "Bearer sophidora_invalid")
	equal(t, "bad bearer 401", fmt.Sprint(badBearer.want(401, "GET", restPath+"/space", "").at("statusCode")), "401")

	// Full CRUD lifecycle using Bearer token only.
	sp := meiBearer.want(200, "POST", restPath+"/space", `{"key":"PAT","name":"PAT Space"}`)
	spID := fmt.Sprintf("%.0f", sp.at("id").(float64))
	meiBearer.want(200, "GET", restPath+"/space", "")
	meiBearer.want(200, "GET", restPath+"/space/PAT", "")
	meiBearer.want(200, "GET", restPath+"/space/PAT/content", "")

	created := meiBearer.want(200, "POST", restPath+"/content", `{"type":"page","title":"Top","space":{"key":"PAT"},"body":{"storage":{"value":"<p>Hello</p>","representation":"storage"}}}`)
	topID := created.at("id").(string)
	child := meiBearer.want(200, "POST", restPath+"/content", `{"type":"page","title":"Nested","space":{"key":"PAT"},"ancestors":[{"id":"`+topID+`"}],"body":{"storage":{"value":"<p>Sub</p>","representation":"storage"}}}`)
	childID := child.at("id").(string)

	meiBearer.want(200, "GET", restPath+"/content?spaceKey=PAT", "")
	meiBearer.want(200, "GET", restPage+topID+"?expand=body.storage,version", "")
	meiBearer.want(200, "PUT", restPage+topID, `{"id":"`+topID+`","type":"page","title":"Top v2","body":{"storage":{"value":"<p>Two</p>","representation":"storage"}},"version":{"number":2}}`)
	meiBearer.want(200, "GET", restPage+topID+"/child/page", "")
	meiBearer.want(200, "GET", restPage+topID+"/child/attachment", "")
	meiBearer.want(200, "GET", restPage+topID+"/label", "")
	meiBearer.want(200, "GET", restPage+topID+"/history", "")
	meiBearer.want(200, "GET", restPage+topID+"/version", "")
	meiBearer.want(200, "GET", restPage+topID+"/restriction", "")
	meiBearer.want(200, "GET", restPage+topID+"/restriction/byOperation", "")

	// Read-only Kim (via Bearer) can read, gets 403 on write/delete.
	mei.allow(spID, "everyone", "")
	mei.allow(spID, "person", kimID, "view")
	kimBearer.want(200, "GET", restPage+childID, "")
	kimBearer.want(403, "POST", restPath+"/content", `{"type":"page","title":"No","space":{"key":"PAT"}}`)
	kimBearer.want(403, "PUT", restPage+childID, `{"type":"page","title":"No","body":{"storage":{"value":"<p>x</p>","representation":"storage"}},"version":{"number":2}}`)
	kimBearer.want(403, "DELETE", restPage+childID, "")

	// View restriction on ancestor hides descendant across every v1 endpoint (404).
	mei.restrict(topID, "view")
	for _, path := range []string{
		restPage + childID,
		restPage + childID + "/child/page",
		restPage + childID + "/child/attachment",
		restPage + childID + "/label",
		restPage + childID + "/history",
		restPage + childID + "/version",
		restPage + childID + "/restriction",
		restPage + childID + "/restriction/byOperation",
	} {
		kimBearer.want(404, "GET", path, "")
	}
	kimBearer.want(404, "PUT", restPage+childID, `{"type":"page","title":"No","body":{"storage":{"value":"<p>x</p>","representation":"storage"}},"version":{"number":2}}`)
	kimBearer.want(404, "DELETE", restPage+childID, "")
	equal(t, "search list omits hidden descendant", strings.Contains(kimBearer.want(200, "GET", restPath+"/content?spaceKey=PAT", "").column("title"), "Nested"), false)

	// Cannot delete view-restricted parent while it has children (Decision 31).
	meiBearer.want(400, "DELETE", restPage+topID, "")
	meiBearer.want(204, "DELETE", restPage+childID, "")
	meiBearer.want(204, "DELETE", restPage+topID, "")
}

// TestRestExpandedChildren follows the links of children that came with a page.
func TestRestExpandedChildren(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work := mei.addSpace("WORK", "Workshop")
	parent := mei.addPage(work, "", "Parent")
	for i := range 26 {
		mei.addPage(work, parent, fmt.Sprintf("Child %02d", i))
		mei.upload(201, parent, fmt.Sprintf("f%02d.txt", i), "x", "")
	}
	got := mei.want(200, "GET", restPage+parent+"?expand=children.page,children.attachment", "")
	for _, kind := range []string{"page", "attachment"} {
		equal(t, kind+": first part", fmt.Sprint(got.at("children", kind, "size")), "25")
		rest := mei.want(200, "GET", got.at("children", kind, "_links", "next").(string), "")
		equal(t, kind+": the rest", fmt.Sprint(rest.at("size"), rest.at("_links", "next")), "1 <nil>")
	}
	kids := mei.want(200, "GET", restPage+parent+"/child/page?limit=25&expand=version", "")
	last := mei.want(200, "GET", kids.at("_links", "next").(string), "")
	equal(t, "the next part is expanded too", fmt.Sprint(last.at("results", 0, "version", "number")), "1")
}

// TestRestRefusedProperties makes sure that a refused request changes nothing.
func TestRestRefusedProperties(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	page := mei.addPage(mei.addSpace("WORK", "Workshop"), "", "Page")
	var all []string
	for i := range 100 {
		all = append(all, fmt.Sprintf(`"k%d":{"value":1}`, i))
	}
	put := func(status, number int, text, properties string) {
		mei.want(status, "PUT", restPage+page, fmt.Sprintf(`{"type":"page","title":"Page","body":{"storage":{"value":"<p>%s</p>","representation":"storage"}},"version":{"number":%d},"metadata":{"properties":{%s}}}`, text, number, properties))
	}
	put(200, 2, "two", strings.Join(all, ","))
	put(400, 3, "three", `"extra":{"value":1}`)
	now := mei.want(200, "GET", restPage+page+"?expand=version,body.storage", "")
	equal(t, "still the old one", fmt.Sprint(now.at("version", "number"), now.at("body", "storage", "value")), "2<p>two</p>")
	put(200, 3, "three", `"k0":{"value":2}`)
}

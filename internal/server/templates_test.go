package server

import (
	"fmt"
	"strings"
	"testing"
)

const (
	ownTemplates = "/api/sophidora/1/templates"
	someText     = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Ask Ada"}]}]}`
)

func (c *client) template(space, name string) string {
	c.site.t.Helper()
	in := ""
	if space != "" {
		in = `"spaceId":"` + space + `",`
	}
	return c.want(201, "POST", ownTemplates, `{`+in+`"name":"`+name+`","document":`+someText+`}`).at("id").(string)
}

func TestTemplates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, kim := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work, shop := mei.addSpace("WORK", "Workshop"), mei.addSpace("SHOP", "Shop")
	report, notes := mei.template(work, "  Report "), mei.template(work, "notes")
	forAll := ada.template("", "Report")
	names := func(c *client, query string) string {
		reply := c.want(200, "GET", ownTemplates+query, "")
		return fmt.Sprint(reply.column("name"), " ", reply.at("canChange"))
	}
	equal(t, "of the space", names(mei, "?spaceId="+work), "notes Report true")
	equal(t, "of another", names(mei, "?spaceId="+shop), " true")
	equal(t, "of the server", names(mei, ""), "Report false")
	equal(t, "for an administrator", names(ada, ""), "Report true")
	equal(t, "for a member", names(kim, "?spaceId="+work), "notes Report false")

	at := ownTemplates + "/" + report
	read := kim.want(200, "GET", at, "")
	equal(t, "read", fmt.Sprint(read.at("name"), read.at("version"), read.at("document", "content", 0, "content", 0, "text")), "Report1Ask Ada")
	body := func(based int, name string) string {
		return fmt.Sprintf(`{"basedOn":%d,"name":"%s","document":%s}`, based, name, someText)
	}
	equal(t, "changed", mei.want(200, "PUT", at, body(1, "Weekly report")).at("version"), 2.0)
	mei.want(409, "PUT", at, body(1, "Weekly"))
	mei.want(400, "PUT", at, body(2, "NOTES"))
	mei.want(400, "PUT", at, body(2, " "))
	mei.want(400, "PUT", at, body(2, strings.Repeat("a", 201)))
	mei.want(400, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"Notes","document":`+someText+`}`)
	mei.want(400, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"None"}`)
	mei.want(400, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"Bad","document":{"type":"text"}}`)

	// Seeing the space isn't enough to change them, and those of the server are for administrators.
	kim.want(403, "PUT", at, body(2, "Mine"))
	kim.want(403, "DELETE", at, "")
	kim.want(403, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"Mine","document":`+someText+`}`)
	mei.want(403, "POST", ownTemplates, `{"name":"Mine","document":`+someText+`}`)
	mei.want(403, "PUT", ownTemplates+"/"+forAll, body(1, "Mine"))
	mei.want(403, "DELETE", ownTemplates+"/"+forAll, "")

	// A page from one, below another page and at the top.
	home := mei.want(200, "GET", spacesPath+"/"+work, "").at("homepageId").(string)
	made := func(status int, c *client, title, rest string) reply {
		return c.want(status, "POST", ownPages[:len(ownPages)-1], `{"spaceId":"`+work+`","title":"`+title+`","document":`+someText+rest+`}`)
	}
	page := made(201, kim, "Week 1", `,"parentId":"`+home+`"`)
	equal(t, "below", page.at("parentId"), home)
	equal(t, "its text", kim.want(200, "GET", pagesPath+"/"+page.at("id").(string)+"?body-format=storage", "").at("body", "storage", "value"), "<p>Ask Ada</p>")
	equal(t, "at the top", made(201, kim, "Week 2", "").at("parentId"), nil)
	made(400, kim, "Week 2", "")
	made(400, kim, "", "")
	made(400, kim, "Week 3", `,"parentId":"999"`)

	// A link in one leads to its page.
	mei.want(200, "PUT", at, `{"basedOn":2,"name":"Linked","document":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"resourceLink","attrs":{"resource":{"name":"ri:page","attrs":{"ri:space-key":"WORK","ri:content-title":"Week 1"}}}}]}]}}`)
	equal(t, "link", mei.want(200, "GET", at, "").at("document", "content", 0, "content", 0, "attrs", "to"), page.at("id"))

	// Whoever may not see the space can't see its templates, nor whether there are any.
	mei.allow(work, "everyone", "")
	for _, request := range [][3]string{{"GET", "", ""}, {"PUT", "", body(3, "Mine")}, {"DELETE", "", ""}} {
		hidden := kim.want(404, request[0], at, request[2])
		equal(t, "says no more than for a missing one", fmt.Sprint(hidden.body), fmt.Sprint(kim.want(404, request[0], ownTemplates+"/999", request[2]).body))
	}
	kim.want(404, "GET", ownTemplates+"?spaceId="+work, "")
	kim.want(404, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"Mine","document":`+someText+`}`)
	made(400, kim, "Week 4", "")
	s.anonymous().want(401, "GET", ownTemplates, "")

	mei.want(204, "DELETE", ownTemplates+"/"+notes, "")
	mei.want(404, "DELETE", ownTemplates+"/"+notes, "")
	s.exec(`INSERT INTO templates (space_id, name, document) SELECT $1, n::text, '{"type":"doc"}' FROM generate_series(1, 99) n`, work)
	mei.want(400, "POST", ownTemplates, `{"spaceId":"`+work+`","name":"Too many","document":`+someText+`}`)
	equal(t, "an empty one", fmt.Sprint(mei.want(200, "GET", ownTemplates+"/"+mei.want(200, "GET", ownTemplates+"?spaceId="+work, "").at("results", 0, "id").(string), "").at("document", "content")), "[]")
}

// Creating a page needs the right for it.
func TestPageWithTextNeedsTheRight(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	secret := mei.addPage(work, "", "Secret")
	mei.restrict(secret, "view")
	create := func(status int, rest string) {
		t.Helper()
		kim.want(status, "POST", ownPages[:len(ownPages)-1], `{"spaceId":"`+work+`","title":"One","document":`+someText+rest+`}`)
	}
	create(400, `,"parentId":"`+secret+`"`)
	mei.allow(work, "everyone", "", "view", "edit")
	create(403, "")
}

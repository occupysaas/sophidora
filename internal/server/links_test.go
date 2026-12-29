package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const inStorage = "?body-format=storage"

func (c *client) writes(space, title, storage string) string {
	c.site.t.Helper()
	body, _ := json.Marshal(map[string]any{"spaceId": space, "title": title, "body": map[string]string{"representation": "storage", "value": storage}})
	return c.want(200, "POST", pagesPath, string(body)).at("id").(string)
}

func toPage(space, title string) string {
	if space != "" {
		space = ` ri:space-key="` + space + `"`
	}
	return `<p><ac:link><ri:page ri:content-title="` + title + `"` + space + `/></ac:link></p>`
}

// leads writes where the first link on a page leads, as its reader gets it.
func (c *client) leads(page string) string {
	c.site.t.Helper()
	attrs := c.want(200, "GET", ownPages+page+"/document", "").at("document", "content", 0, "content", 0, "attrs").(map[string]any)
	names := attrs["resource"].(map[string]any)["attrs"].(map[string]any)
	return fmt.Sprintf("%v %v", names["ri:content-title"], attrs["to"])
}

func (c *client) linksHere(page string) string {
	c.site.t.Helper()
	var all []string
	for _, r := range c.want(200, "GET", ownPages+page+"/links-here", "").at("results").([]any) {
		all = append(all, r.(map[string]any)["title"].(string))
	}
	return strings.Join(all, ", ")
}

func (c *client) retitle(page, title string) {
	c.site.t.Helper()
	c.want(200, "PUT", pagesPath+"/"+page+"/title", fmt.Sprintf(`{"status":"current","title":%q}`, title))
}

func TestLinksBetweenPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work, shop := mei.addSpace("WORK", "Workshop"), mei.addSpace("SHOP", "Shop")
	brakes := mei.addPage(work, "", "Brakes")
	guide := mei.writes(work, "Guide", toPage("", "Brakes"))
	prices := mei.writes(shop, "Prices", toPage("WORK", "Brakes"))
	equal(t, "a link", mei.leads(guide), "Brakes "+brakes)
	equal(t, "from another space", mei.leads(prices), "Brakes "+brakes)
	equal(t, "links here", mei.linksHere(brakes), "Guide, Prices")

	mei.retitle(brakes, "Discs")
	mei.want(201, "POST", ownPages+guide+"/comments", `{"kind":"footer","document":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"resourceLink","attrs":{"resource":{"name":"ri:page","attrs":{"ri:content-title":"Brakes"}}}}]}]}}`)
	equal(t, "in a comment, by its earlier title", mei.want(200, "GET", ownPages+guide+"/comments", "").at("results", 0, "comment", "document", "content", 0, "content", 0, "attrs").(map[string]any)["toName"], "Discs")
	equal(t, "after a rename", mei.leads(guide)+", "+mei.leads(prices), "Discs "+brakes+", Discs "+brakes)
	equal(t, "in storage format", mei.want(200, "GET", pagesPath+"/"+prices+inStorage, "").at("body", "storage", "value"), toPage("WORK", "Discs"))
	equal(t, "still", mei.linksHere(brakes), "Guide, Prices")

	// Another page with the old title doesn't get the links.
	other := mei.addPage(work, "", "Brakes")
	mei.retitle(guide, "Manual")
	equal(t, "the page itself has another title", mei.leads(guide), "Discs "+brakes)
	equal(t, "none to the other", mei.linksHere(other), "")

	// What was read is written back, by a program and by the editor.
	was := mei.want(200, "GET", pagesPath+"/"+prices+inStorage, "")
	mei.want(200, "PUT", pagesPath+"/"+prices, fmt.Sprintf(`{"id":%q,"status":"current","title":"Prices","version":{"number":2},"body":{"representation":"storage","value":%q}}`, prices, was.at("body", "storage", "value")))
	equal(t, "saved by a program", mei.leads(prices), "Discs "+brakes)
	read := mei.want(200, "GET", ownPages+guide+"/document", "")
	document, _ := json.Marshal(read.at("document"))
	mei.want(200, "PUT", ownPages+guide+"/document", fmt.Sprintf(`{"basedOn":2,"title":"Manual","document":%s}`, document))
	equal(t, "saved by the editor", mei.leads(guide), "Discs "+brakes)
	var stored string
	if err := s.db.QueryRow(t.Context(), "SELECT document::text FROM page_versions WHERE page_id = $1 AND number = 3", guide).Scan(&stored); err != nil || strings.Contains(stored, "toName") {
		t.Errorf("stored %s, %v", stored, err)
	}

	// A copy, an old version, and a page that comes later.
	copied := mei.want(201, "POST", ownPages+prices+"/copy", `{"title":"Copy"}`).at("id").(string)
	mei.retitle(brakes, "Rotors")
	equal(t, "a copy", mei.leads(copied), "Rotors "+brakes)
	open := mei.writes(work, "Open", toPage("", "Later"))
	equal(t, "nothing there", mei.leads(open), "Later <nil>")
	later := mei.addPage(work, "", "Later")
	equal(t, "there now", mei.leads(open)+", "+mei.linksHere(later), "Later "+later+", Open")
	mei.retitle(later, "Soon")
	equal(t, "and renamed", mei.leads(open)+", "+mei.linksHere(later), "Soon "+later+", Open")
	mei.want(204, "DELETE", pagesPath+"/"+later, "")
	equal(t, "in the trash", mei.leads(open), "Later <nil>")
	mei.writes(work, "Address", `<p><a href="/pages/`+brakes+`?x=1">there</a></p>`)
	equal(t, "by its address", mei.linksHere(brakes), "Address, Copy, Manual, Prices")

	equal(t, "find", mei.want(200, "GET", "/api/sophidora/1/pages?query="+url.QueryEscape("ROT"), "").at("results", 0, "title"), "Rotors")
	mei.want(400, "GET", "/api/sophidora/1/pages?query="+strings.Repeat("x", 256), "")
	r := mei.want(200, "GET", ownPages+brakes+"/links-here?limit=3", "")
	r = mei.want(200, "GET", r.at("_links", "next").(string), "")
	equal(t, "the rest", fmt.Sprintf("%d %v", len(r.at("results").([]any)), r.at("results", 0, "title")), "1 Prices")
}

func TestLinksToWhatNobodySees(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	work := mei.addSpace("WORK", "Workshop")
	secret := mei.addPage(work, "", "Secret")
	guide := mei.writes(work, "Guide", toPage("", "Secret"))
	from := mei.writes(work, "From", toPage("", "Guide"))
	other := s.signIn("kim@example.com")
	equal(t, "open", other.leads(guide), "Secret "+secret)
	mei.restrict(secret, "view")
	mei.retitle(secret, "Merger")
	equal(t, "neither its address nor its new title", other.leads(guide), "Secret <nil>")
	equal(t, "to choose", len(other.want(200, "GET", "/api/sophidora/1/pages?query=merger", "").at("results").([]any)), 0)
	other.want(404, "GET", ownPages+secret+"/links-here", "")
	// Someone who can't see it doesn't break it.
	document, _ := json.Marshal(other.want(200, "GET", ownPages+guide+"/document", "").at("document"))
	other.want(200, "PUT", ownPages+guide+"/document", fmt.Sprintf(`{"basedOn":1,"title":"Guide","document":%s}`, document))
	equal(t, "for the one who can", mei.leads(guide), "Merger "+secret)
	mei.restrict(from, "view")
	equal(t, "a hidden page that links", other.linksHere(guide)+"; "+mei.linksHere(guide), "; From")

	// People, and in comments.
	mention := func(account string) string {
		return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"resourceLink","attrs":{"to":"x","toName":"Nobody","resource":{"name":"ri:user","attrs":{"ri:account-id":"` + account + `"}}}}]}]}`
	}
	ada.want(201, "POST", ownPages+guide+"/comments", `{"kind":"footer","document":`+mention(strings.ReplaceAll(kim, "-", ""))+`}`)
	ada.want(201, "POST", ownPages+guide+"/comments", `{"kind":"footer","document":`+mention("00000000-0000-0000-0000-000000000000")+`}`)
	all := mei.want(200, "GET", ownPages+guide+"/comments", "")
	at := func(n int) any {
		return all.at("results", n, "comment", "document", "content", 0, "content", 0, "attrs").(map[string]any)["toName"]
	}
	equal(t, "mentions", fmt.Sprintf("%v %v", at(1), at(0)), "Kim Lind <nil>")
}

func TestIncludedPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	space := ada.addSpace("WORK", "Workshop")
	plan := ada.writes(space, "Plan", "<p>Text</p>")
	page := ada.writes(space, "Home of it", `<ac:structured-macro ac:name="include"><ac:parameter ac:name="">Plan</ac:parameter></ac:structured-macro>`)
	shows := func(c *client) string {
		t.Helper()
		attrs := c.want(200, "GET", ownPages+page+"/document", "").at("document", "content", 0, "attrs").(map[string]any)
		return fmt.Sprint(attrs["parameters"].([]any)[0].(map[string]any)["value"], " ", attrs["to"])
	}
	equal(t, "leads", shows(mei), "Plan "+plan)
	equal(t, "counts as a link", ada.linksHere(plan), "Home of it")
	ada.retitle(plan, "New plan")
	equal(t, "follows the title", shows(mei), "New plan "+plan)
	ada.restrict(plan, "view")
	equal(t, "says nothing about a hidden page", shows(mei), "Plan <nil>")
}

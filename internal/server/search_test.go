package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/occupysaas/sophidora/internal/search"
)

func (s *site) index() {
	s.t.Helper()
	if err := (&search.Service{DB: s.db}).Index(s.t.Context()); err != nil {
		s.t.Fatal(err)
	}
}

const ownSearch = "/api/sophidora/1/search?query="

// finds writes the titles of what a search finds, best first.
func (c *client) finds(query string, more ...string) string {
	c.site.t.Helper()
	var all []string
	for _, r := range c.want(200, "GET", ownSearch+url.QueryEscape(query)+strings.Join(more, ""), "").at("results").([]any) {
		all = append(all, r.(map[string]any)["title"].(string))
	}
	return strings.Join(all, ", ")
}

func TestSearch(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	work, shop := mei.addSpace("WORK", "Workshop"), mei.addSpace("SHOP", "Shop")
	brakes, tyres := mei.addPage(work, "", "Brakes"), mei.addPage(work, "", "Tyres")
	prices := ada.addPage(shop, "", "Prices")
	ada.save(200, tyres, 1, "Tyres", "Never near the brakes. Prüfen: 東京都")
	mei.upload(201, brakes, "brake plan.pdf", "x", "")
	s.index()
	equal(t, "a title counts most, and then a file's name", mei.finds("brake"), "Brakes, brake plan.pdf, Tyres")
	mei.addPage(work, "", "Lamp")
	mei.addPage(work, "", "Lamps")
	mei.addPage(work, "", "Lampshade")
	s.index()
	equal(t, "a whole word counts more than a beginning", mei.finds("lamp"), "Lamp, Lampshade, Lamps")
	equal(t, "also with another word", mei.finds("tex lamp"), "Lamp, Lampshade, Lamps")
	equal(t, "all words", mei.finds("BRAKES near"), "Tyres")
	equal(t, "without accents", mei.finds("prufen"), "Tyres")
	equal(t, "without spaces", mei.finds("京都")+mei.finds("東")+mei.finds("都"), "TyresTyresTyres")
	equal(t, "neither here", mei.finds("東北"), "")
	equal(t, "nothing to find", mei.finds("&|!'"), "")
	r := mei.want(200, "GET", ownSearch+"near", "")
	equal(t, "excerpt", fmt.Sprint(r.at("results", 0, "excerpt", 1)), "map[match:true text:near]")
	r = mei.want(200, "GET", ownSearch+"plan", "")
	equal(t, "file", fmt.Sprintf("%v %v %v %v", r.at("results", 0, "type"), r.at("results", 0, "pageId"), r.at("results", 0, "pageTitle"), r.at("results", 0, "spaceName")), "attachment "+brakes+" Brakes Workshop")

	equal(t, "in a space", mei.finds("text", "&spaceId="+shop), "Prices")
	equal(t, "by a person", mei.finds("brakes", "&authorId="+strings.ReplaceAll(s.ada, "-", "")), "Tyres")
	s.exec("UPDATE pages SET modified_at = '2026-03-05 23:30:00Z' WHERE id = $1", brakes)
	equal(t, "on a day", mei.finds("brakes", "&modifiedAfter=2026-03-05", "&modifiedBefore=2026-03-05"), "Brakes")
	equal(t, "before it", mei.finds("brakes", "&modifiedBefore=2026-03-04"), "")
	for _, wrong := range []string{"", "%20", "x&spaceId=a", "x&authorId=1", "x&modifiedAfter=2026-02-30", "x&cursor=x", "x&limit=101", strings.Repeat("x", 501)} {
		mei.want(400, "GET", ownSearch+wrong, "")
	}

	// In parts.
	var all []string
	next := ownSearch + "brakes&limit=1"
	for n := 0; next != "" && n < 5; n++ {
		r := mei.want(200, "GET", next, "")
		all = append(all, r.at("results", 0, "title").(string))
		next, _ = r.body.(map[string]any)["_links"].(map[string]any)["next"].(string)
	}
	equal(t, "one at a time", strings.Join(all, ", "), "Brakes, Tyres")

	// Whatever changes is found as it is now.
	mei.want(200, "PUT", pagesPath+"/"+brakes+"/title", `{"status":"current","title":"Discs"}`)
	mei.save(200, tyres, 2, "Tyres", "Nothing")
	s.index()
	equal(t, "after a change", mei.finds("discs")+"; "+mei.finds("brakes"), "Discs; ")
	equal(t, "file", mei.finds("brake"), "brake plan.pdf")
	mei.remove(brakes, "archived", false)
	equal(t, "archived", mei.finds("discs")+"; "+mei.finds("discs", "&archived=true"), "; Discs")
	mei.want(204, "DELETE", pagesPath+"/"+brakes, "")
	equal(t, "in the trash", mei.finds("discs")+mei.finds("brake"), "")
	ada.want(204, "DELETE", pagesPath+"/"+prices, "")
	ada.want(204, "DELETE", pagesPath+"/"+prices+"?purge=true", "")
	s.index()

	equal(t, "spaces", mei.want(200, "GET", ownSpaces[:len(ownSpaces)-1]+"?query=sho", "").at("results", 0, "name"), "Shop")
}

func TestSearchFindsOnlyWhatSomeoneSees(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	mei, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	above := mei.addPage(work, "", "Secret plan")
	below := mei.addPage(work, above, "Plan below")
	mei.upload(201, below, "plan.txt", "x", "")
	s.index()
	spaces := func() int {
		return len(other.want(200, "GET", ownSpaces[:len(ownSpaces)-1]+"?query=workshop", "").at("results").([]any))
	}
	equal(t, "open", len(strings.Split(other.finds("plan"), ", ")), 3)
	mei.restrict(above, "view")
	equal(t, "below a hidden page", other.finds("plan"), "")
	mei.restrict(above, "none")
	mei.allow(work, "everyone", "")
	equal(t, "in a hidden space", fmt.Sprint(other.finds("plan"), spaces()), "0")
	mei.allow(work, "person", kim, "view")
	equal(t, "allowed", fmt.Sprint(len(strings.Split(other.finds("plan"), ", ")), spaces()), "3 1")
}

// A page that can't be prepared doesn't keep the others waiting.
func TestSearchAfterAFailure(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work := mei.addSpace("WORK", "Workshop")
	bad := mei.addPage(work, "", "Bad")
	mei.addPage(work, "", "Good")
	s.exec(`UPDATE page_versions SET document = '{"type": 5}' WHERE page_id = $1`, bad)
	s.index()
	equal(t, "the other", mei.finds("text"), "Good")
}

// Whoever deletes a page has it locked, and then needs what waits for it.
func TestSearchDoesNotWaitForADeletion(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work := mei.addSpace("WORK", "Workshop")
	page := mei.addPage(work, "", "Brakes")
	mei.addPage(work, "", "Tyres")
	mei.upload(201, page, "brakes.txt", "x", "")
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM pages WHERE id = $1 FOR UPDATE", page); err != nil {
		t.Fatal(err)
	}
	s.index()
	equal(t, "meanwhile", mei.finds("tyres")+"; "+mei.finds("brakes"), "Tyres; ")
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.index()
	equal(t, "afterwards", mei.finds("brakes"), "Brakes, brakes.txt")
}

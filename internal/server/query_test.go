package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const byQuery = "/api/sophidora/1/search?cql="

func (c *client) asks(cql string, more ...string) string {
	c.site.t.Helper()
	var all []string
	for _, r := range c.want(200, "GET", byQuery+url.QueryEscape(cql)+strings.Join(more, ""), "").at("results").([]any) {
		all = append(all, r.(map[string]any)["title"].(string))
	}
	return strings.Join(all, ", ")
}

func TestSearchByQuery(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work, shop := mei.addSpace("WORK", "Home of work"), mei.addSpace("SHOP", "Home of the shop")
	brakes := mei.addPage(work, "", "Brakes")
	pads := mei.addPage(work, brakes, "Pads")
	discs := mei.addPage(work, pads, "Discs")
	tyres := kim.addPage(shop, "", "Tyres")
	mei.save(200, tyres, 1, "Tyres", "To be or not to be, says the 東京都abc rider")
	mei.save(200, pads, 1, "Pads", "Pads for the brakes. Be to")
	mei.upload(201, brakes, "brake plan.pdf", "x", "")
	mei.label(200, pads, `{"add":["how-to","old"]}`)
	mei.label(200, tyres, `{"add":["how-to"]}`)
	for i, page := range []string{brakes, pads, discs, tyres} {
		s.exec(fmt.Sprintf("UPDATE pages SET created_at = '2026-03-0%d 10:00Z', modified_at = '2026-04-0%d 10:00Z' WHERE id = $1", i+1, 9-i), page)
	}
	s.exec("UPDATE attachments SET created_at = '2026-05-01', modified_at = '2026-05-01'")
	s.index()

	pages := ` and title in (Brakes, Pads, Discs, Tyres, "brake plan.pdf") order by title`
	for cql, want := range map[string]string{
		`type = page`:                                    "Brakes, Discs, Pads, Tyres",
		`type = attachment`:                              "brake plan.pdf",
		`type != page`:                                   "brake plan.pdf",
		`type in (blogpost, page)`:                       "Brakes, Discs, Pads, Tyres",
		`type = blogpost`:                                "",
		`space = work`:                                   "brake plan.pdf, Brakes, Discs, Pads",
		`space not in (WORK, NONE)`:                      "Tyres",
		`id = ` + pads:                                   "Pads",
		`parent = ` + brakes:                             "Pads",
		`ancestor = ` + brakes:                           "Discs, Pads",
		`ancestor != ` + brakes:                          "brake plan.pdf, Brakes, Tyres",
		`ancestor in (` + pads + `, 99999)`:              "Discs",
		`label = "How-To"`:                               "Pads, Tyres",
		`label = how-to and label != old`:                "Tyres",
		`not (label = old or type = attachment)`:         "Brakes, Discs, Tyres",
		`creator = currentUser()`:                        "brake plan.pdf, Brakes, Discs, Pads",
		`creator = ` + kimID:                             "Tyres",
		`contributor = currentUser() and space = SHOP`:   "Tyres",
		`contributor != ` + kimID:                        "brake plan.pdf, Brakes, Discs, Pads",
		`owner = ` + kimID:                               "Tyres",
		`watcher = currentUser() and type = page`:        "Brakes, Discs, Pads, Tyres",
		`created = 2026-03-02`:                           "Pads",
		`created <= 2026-03-02`:                          "Brakes, Pads",
		`created > "2026/03/02"`:                         "brake plan.pdf, Discs, Tyres",
		`lastmodified >= "2026-04-09 10:00"`:             "brake plan.pdf, Brakes",
		`lastmodified < "2026-04-07 10:00"`:              "Tyres",
		`created != 2026-03-02 and created < now("+1y")`: "brake plan.pdf, Brakes, Discs, Tyres",
		`title ~ brake`:                                  "brake plan.pdf",
		`title ~ "brake*"`:                               "brake plan.pdf, Brakes",
		`title !~ "brake*"`:                              "Discs, Pads, Tyres",
		`title ~ rider`:                                  "",
		`text ~ "brakes"`:                                "Brakes, Pads",
		`text ~ "be to"`:                                 "Pads, Tyres",
		`text ~ "\"be to\""`:                             "Pads",
		`text ~ "\"to be or not to be\""`:                "Tyres",
		`text ~ "京都" or text ~ "\"東京都abc rider\""`:       "Tyres",
		`text ~ "東"`:                                     "Tyres",
	} {
		equal(t, cql, mei.asks("("+cql+")"+pages), want)
	}
	equal(t, "exact titles", mei.asks(`title = brakes`), "")
	equal(t, "newest first", mei.asks(`type = page and creator = currentUser() and title in (Brakes, Pads, Discs)`), "Brakes, Pads, Discs")
	equal(t, "best first", mei.asks(`text ~ brakes`), "Brakes, Pads")
	equal(t, "in an order", mei.asks(`title in (Brakes, Tyres, Pads) order by space, created desc`), "Tyres, Pads, Brakes")
	reply := mei.want(200, "GET", byQuery+"text+~+rider+and+text+!~+pads", "")
	equal(t, "marked", fmt.Sprint(reply.at("results", 0, "excerpt", 1)), "map[match:true text:rider]")

	var all []string
	next := byQuery + url.QueryEscape(`type = page and title != "Home" order by id`) + "&limit=2"
	for n := 0; next != "" && n < 9; n++ {
		r := mei.want(200, "GET", next, "")
		all = append(all, r.column("title"))
		next, _ = r.body.(map[string]any)["_links"].(map[string]any)["next"].(string)
	}
	equal(t, "in parts", strings.Join(all, " | "), "Home of work Home of the shop | Brakes Pads | Discs Tyres")

	wrong := mei.want(400, "GET", byQuery+"type+%3D+page+and+macro+%3D+jira", "")
	equal(t, "says where", wrong.at("error", "fields", "cql"), "Line 1, column 17: the field macro isn't supported yet.")
	for _, bad := range []string{"", "+", "label+%3D+%22a+b%22", "title+~+%22!%22", "id=1&query=a", "id=1&spaceId=1", "id=1&cursor=x", "title%3D%22%00%22"} {
		mei.want(400, "GET", byQuery+bad, "")
	}

	mei.remove(discs, "archived", false)
	equal(t, "archived", mei.asks(`title = Discs`)+"; "+mei.asks(`title = Discs`, "&archived=true"), "; Discs")

	// Nothing tells someone of what they can't see, also not a NOT or an order.
	mei.restrict(brakes, "view")
	for _, cql := range []string{`id = ` + brakes, `ancestor = ` + brakes, `parent = ` + brakes, `not id = 99999 and space = WORK and title != "Home of work"`, `text ~ pads`, `label = old`, `type = attachment`} {
		equal(t, "hidden: "+cql, kim.asks(cql), "")
	}
	equal(t, "says no more than for a missing one", kim.asks(`space = WORK or id = 1 order by title`, "&archived=true"), "Home of work")
}

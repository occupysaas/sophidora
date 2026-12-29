package server

import (
	"fmt"
	"strings"
	"testing"
)

const ownLabels = "/api/sophidora/1/labels"

func (c *client) label(status int, page, body string) string {
	c.site.t.Helper()
	reply := c.want(status, "POST", ownPages+page+"/labels", body)
	if status != 200 {
		return ""
	}
	return fmt.Sprint(reply.at("labels"))
}

// labels lists those in use, each with how many pages have it.
func (c *client) labels(query string) string {
	c.site.t.Helper()
	var all []string
	for _, r := range c.want(200, "GET", ownLabels+query, "").at("results").([]any) {
		r := r.(map[string]any)
		all = append(all, fmt.Sprintf("%v %v", r["name"], r["pages"]))
	}
	return strings.Join(all, ", ")
}

func TestLabels(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work, shop := mei.addSpace("WORK", "Workshop"), mei.addSpace("SHOP", "Shop")
	brakes, tyres, prices := mei.addPage(work, "", "Brakes"), mei.addPage(work, "", "Tyres"), mei.addPage(shop, "", "Prices")
	equal(t, "in small letters, each once", mei.label(200, brakes, `{"add":["Safety","  how-to ","safety","größe_2"]}`), "[größe_2 how-to safety]")
	equal(t, "on the page", fmt.Sprint(mei.want(200, "GET", ownPages+brakes+"/document", "").at("labels")), "[größe_2 how-to safety]")
	equal(t, "added and removed", mei.label(200, brakes, `{"add":["old"],"remove":["GRÖSSE_2","größe_2","none"]}`), "[how-to old safety]")
	equal(t, "nothing to do", mei.label(200, tyres, `{}`), "[]")
	mei.label(200, tyres, `{"add":["safety"]}`)
	mei.label(200, prices, `{"add":["safety"]}`)
	for _, wrong := range []string{`""`, `" "`, `"a b"`, `"a,b"`, `"my:a"`, `"a\u0000"`, `"` + strings.Repeat("a", 256) + `"`, `"a"` + strings.Repeat(`,"a"`, 100)} {
		mei.label(400, brakes, `{"add":[`+wrong+`]}`)
	}
	var many []string
	for i := range 98 {
		many = append(many, fmt.Sprintf(`"l%d"`, i))
	}
	mei.label(400, brakes, `{"add":[`+strings.Join(many, ",")+`]}`)
	equal(t, "too many change nothing", mei.label(200, brakes, `{}`), "[how-to old safety]")

	equal(t, "all", mei.labels(""), "how-to 1, old 1, safety 3")
	equal(t, "some", mei.labels("?query=O"), "how-to 1, old 1")
	equal(t, "of a space", mei.labels("?spaceId="+shop), "safety 1")
	equal(t, "part", mei.labels("?limit=2"), "how-to 1, old 1")
	next := mei.want(200, "GET", ownLabels+"?limit=2", "").at("_links", "next").(string)
	equal(t, "next part", mei.labels(strings.TrimPrefix(next, ownLabels)), "safety 3")

	s.index()
	equal(t, "found by label", mei.finds("", "&label=SAFETY"), "Prices, Tyres, Brakes")
	equal(t, "in a space", mei.finds("", "&label=safety&spaceId="+work), "Tyres, Brakes")
	equal(t, "with words", mei.finds("brak", "&label=safety"), "Brakes")
	equal(t, "words that are none", mei.finds("!", "&label=safety"), "")
	first := mei.want(200, "GET", ownSearch+"&label=safety&limit=2", "")
	equal(t, "next part", mei.want(200, "GET", first.at("_links", "next").(string), "").column("title"), "Brakes")
	mei.want(400, "GET", ownSearch+"&label=a+b", "")
	mei.want(400, "GET", ownSearch, "")

	copied := mei.want(201, "POST", ownPages+brakes+"/copy", `{"parentId":null,"title":"Copy"}`).at("id").(string)
	equal(t, "a copy has them too", mei.label(200, copied, `{}`), "[how-to old safety]")
	mei.remove(copied, "archived", false)
	mei.label(400, copied, `{"add":["a"]}`)
	equal(t, "archived pages don't count", mei.labels("?query=old"), "old 1")

	// Nobody hears of labels on pages that they can't see.
	equal(t, "open", kim.labels("?spaceId="+work), "how-to 1, old 1, safety 2")
	mei.restrict(brakes, "view")
	equal(t, "hidden", kim.labels("?spaceId="+work), "safety 1")
	equal(t, "hidden in the search", kim.finds("", "&label=how-to"), "")
}

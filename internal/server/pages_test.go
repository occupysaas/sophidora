package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/occupysaas/sophidora/internal/store/storetest"
)

const (
	pagesPath = "/wiki/api/v2/pages"
	ownPages  = "/api/sophidora/1/pages/"
)

// quoted is text as JSON.
func quoted(text string) string {
	data, _ := json.Marshal(text)
	return string(data)
}

// addPage creates a page with a paragraph and returns its id. An empty parent
// means the space's home page.
func (c *client) addPage(space, parent, title string) string {
	c.site.t.Helper()
	more := ""
	if parent != "" {
		more = `,"parentId":"` + parent + `"`
	}
	return c.want(200, "POST", pagesPath, fmt.Sprintf(`{"spaceId":%q,"title":%s%s,"body":{"representation":"storage","value":"<p>Text</p>"}}`, space, quoted(title), more)).at("id").(string)
}

// home returns the id of a space's home page.
func (c *client) home(space string) string {
	c.site.t.Helper()
	return c.want(200, "GET", spacesPath+"/"+space, "").at("homepageId").(string)
}

func (c *client) storage(page string) string {
	c.site.t.Helper()
	return c.want(200, "GET", pagesPath+"/"+page+"?body-format=storage", "").at("body", "storage", "value").(string)
}

// outline draws the tree below parent, such as "A(B C)".
func (c *client) outline(space, parent string) string {
	c.site.t.Helper()
	path := ownSpaces + space + "/tree"
	if parent != "" {
		path += "?parentId=" + parent
	}
	var all []string
	for _, item := range c.want(200, "GET", path, "").at("results").([]any) {
		item := item.(map[string]any)
		name := item["title"].(string)
		below := ""
		if item["hasChildren"] == true {
			below = "(" + c.outline(space, item["id"].(string)) + ")"
		}
		all = append(all, name+below)
	}
	return strings.Join(all, " ")
}

func (c *client) move(status int, page, parent, after string) reply {
	c.site.t.Helper()
	null := func(id string) string {
		if id == "" {
			return "null"
		}
		return `"` + id + `"`
	}
	return c.want(status, "POST", ownPages+page+"/move", `{"parentId":`+null(parent)+`,"after":`+null(after)+`}`)
}

func TestPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	space := ada.addSpace("WORK", "Workshop")
	home := ada.home(space)
	equal(t, "home page", ada.want(200, "GET", pagesPath+"/"+home, "").at("title"), "Workshop")

	source := `<h2>Before</h2><p>Check <strong>all</strong> pads.</p><acme:thing a="1">x</acme:thing>`
	made := mei.want(200, "POST", pagesPath, fmt.Sprintf(`{"spaceId":%q,"title":" Brakes ","body":{"storage":{"representation":"storage","value":%s}}}`, space, quoted(source)))
	id := made.at("id").(string)
	for name, want := range map[string]any{"title": "Brakes", "status": "current", "spaceId": space, "parentId": home, "parentType": "page", "authorId": s.mei, "ownerId": s.mei} {
		equal(t, name, made.at(name), want)
	}
	equal(t, "version", made.at("version", "number"), 1.0)
	equal(t, "link", made.at("_links", "webui"), "/pages/"+id)
	equal(t, "body only if asked for", len(made.at("body").(map[string]any)), 0)
	equal(t, "body", mei.storage(id), source)
	top := mei.want(200, "POST", pagesPath+"?root-level=true", fmt.Sprintf(`{"spaceId":%q,"title":"Top"}`, space))
	equal(t, "parent at the top", top.at("parentId"), nil)
	equal(t, "empty body", mei.storage(top.at("id").(string)), "")

	change := func(number int, title string) string {
		return fmt.Sprintf(`{"id":%q,"status":"current","title":%q,"body":{"representation":"storage","value":"<p>New</p>"},"version":{"number":%d,"message":"Why"}}`, id, title, number)
	}
	ada.want(409, "PUT", pagesPath+"/"+id, change(1, "Brakes"))
	ada.want(409, "PUT", pagesPath+"/"+id, change(3, "Brakes"))
	changed := ada.want(200, "PUT", pagesPath+"/"+id, change(2, "Discs"))
	equal(t, "message", changed.at("version", "message"), "Why")
	equal(t, "who changed it", changed.at("version", "authorId"), s.ada)
	equal(t, "who made it", changed.at("authorId"), s.mei)
	old := ada.want(200, "GET", pagesPath+"/"+id+"?version=1&body-format=storage", "")
	equal(t, "old title", old.at("title"), "Brakes")
	equal(t, "old body", old.at("body", "storage", "value"), source)
	ada.want(404, "GET", pagesPath+"/"+id+"?version=9", "")

	renamed := ada.want(200, "PUT", pagesPath+"/"+id+"/title", `{"status":"current","title":"Pads"}`)
	equal(t, "renaming is a version", renamed.at("version", "number"), 3.0)
	equal(t, "body after renaming", ada.storage(id), "<p>New</p>")
	taken := ada.want(400, "PUT", pagesPath+"/"+id+"/title", `{"status":"current","title":"Top"}`)
	equal(t, "message for a taken title", taken.at("error", "fields", "title") != nil, true)

	base := fmt.Sprintf(`"spaceId":%q,"title":"x"`, space)
	for _, body := range []string{
		`{"spaceId":"999","title":"x"}`,
		`{"spaceId":"x","title":"x"}`,
		`{"spaceId":"` + space + `"}`,
		`{"spaceId":"` + space + `","title":"` + strings.Repeat("a", 256) + `"}`,
		`{` + base + `,"status":"draft"}`,
		`{` + base + `,"parentId":"999"}`,
		`{` + base + `,"parentId":"x"}`,
		`{` + base + `,"subtype":"live"}`,
		`{` + base + `,"body":{"representation":"wiki","value":"x"}}`,
		`{` + base + `,"body":{"value":"x"}}`,
		`{` + base + `,"body":{"atlas_doc_format":{"representation":"atlas_doc_format","value":"{}"}}}`,
		`{` + base + `,"body":{"representation":"storage","value":"a\u0000"}}`,
	} {
		ada.want(400, "POST", pagesPath, body)
	}
	ada.want(400, "POST", pagesPath+"?private=true", `{`+base+`}`)
	ada.want(400, "POST", pagesPath+"?root-level=true", `{`+base+`,"parentId":"`+home+`"}`)
	ada.want(400, "GET", pagesPath+"/"+id+"?body-format=view", "")
	ada.want(400, "GET", pagesPath+"/"+id+"?get-draft=true", "")
	ada.want(404, "GET", pagesPath+"/999", "")
	ada.want(200, "PUT", pagesPath+"/"+id, strings.Replace(change(4, "Pads"), `{"id"`, `{"ownerId":"`+s.ada+`","id"`, 1))
	ada.want(400, "PUT", pagesPath+"/"+id, strings.Replace(change(5, "Pads"), `{"id"`, `{"ownerId":"nobody","id"`, 1))
	equal(t, "failed changes leave no version", ada.want(200, "GET", pagesPath+"/"+id, "").at("version", "number"), 4.0)

	nobody := s.anonymous()
	for _, o := range [][2]string{{"GET", pagesPath}, {"POST", pagesPath}, {"GET", pagesPath + "/" + id}, {"PUT", pagesPath + "/" + id}, {"DELETE", pagesPath + "/" + id},
		{"PUT", pagesPath + "/" + id + "/title"}, {"GET", pagesPath + "/" + id + "/direct-children"}, {"GET", pagesPath + "/" + id + "/ancestors"},
		{"GET", spacesPath + "/" + space + "/pages"}, {"GET", ownSpaces + space + "/tree"}, {"GET", ownPages + id + "/document"}, {"PUT", ownPages + id + "/document"},
		{"POST", ownPages + id + "/move"}, {"POST", ownPages + id + "/copy"}} {
		nobody.want(401, o[0], o[1], "{}")
	}
}

func TestPageDocuments(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	space := c.addSpace("WORK", "Workshop")
	home := c.home(space)
	empty := c.want(200, "GET", ownPages+home+"/document", "")
	equal(t, "content of an empty page", len(empty.at("document", "content").([]any)), 0)
	save := func(basedOn int, content string) string {
		return fmt.Sprintf(`{"basedOn":%d,"title":"Workshop","document":{"type":"doc","content":[%s]}}`, basedOn, content)
	}
	text := `{"type":"paragraph","content":[{"type":"text","text":"a < b","marks":[{"type":"strong"}]}]}`
	saved := c.want(200, "PUT", ownPages+home+"/document", save(1, text))
	equal(t, "version", saved.at("version", "number"), 2.0)
	equal(t, "text", saved.at("document", "content", 0, "content", 0, "text"), "a < b")
	equal(t, "as storage format", c.storage(home), "<p><strong>a &lt; b</strong></p>")
	c.want(409, "PUT", ownPages+home+"/document", save(1, text))
	c.want(400, "PUT", ownPages+home+"/document", save(2, `{"type":"script"}`))
	c.want(400, "PUT", ownPages+home+"/document", save(2, `{"type":"storage","attrs":{"name":"p","source":"<p>"}}`))
	c.want(400, "PUT", ownPages+home+"/document", `{"basedOn":2,"title":"Workshop"}`)
	c.want(413, "PUT", ownPages+home+"/document", save(2, strings.Repeat(" ", 21<<20)+text))
	c.want(400, "PUT", ownPages+home+"/document", save(2, `{"type":"paragraph","content":[{"type":"text","text":"`+strings.Repeat("a", 6<<20)+`"}]}`))
}

func TestPageTree(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	space, other := c.addSpace("WORK", "Home"), c.addSpace("SHOP", "Shop")
	home := c.home(space)
	ids := map[string]string{"Home": home}
	for _, o := range [][2]string{{"A", "Home"}, {"B", "Home"}, {"C", "Home"}, {"A1", "A"}, {"A2", "A"}, {"A11", "A1"}} {
		ids[o[0]] = c.addPage(space, ids[o[1]], o[0])
	}
	is := func(want string) {
		t.Helper()
		equal(t, "tree", c.outline(space, ""), want)
	}
	is("Home(A(A1(A11) A2) B C)")
	c.move(204, ids["C"], home, "")
	is("Home(C A(A1(A11) A2) B)")
	c.move(204, ids["C"], home, ids["A"])
	is("Home(A(A1(A11) A2) C B)")
	c.move(204, ids["A1"], home, ids["B"])
	is("Home(A(A2) C B A1(A11))")
	c.move(204, ids["B"], ids["A11"], "")
	is("Home(A(A2) C A1(A11(B)))")
	c.move(204, ids["C"], "", home)
	is("Home(A(A2) A1(A11(B))) C")

	c.move(400, ids["A1"], ids["A1"], "")
	c.move(400, ids["A1"], ids["B"], "")
	c.move(400, home, ids["B"], "")
	c.move(400, ids["A"], home, ids["A"])
	c.move(400, ids["A"], home, ids["B"])
	c.move(400, ids["A"], c.home(other), "")
	c.move(400, ids["A"], "999", "")
	c.move(404, "999", home, "")
	is("Home(A(A2) A1(A11(B))) C")

	equal(t, "ancestors", c.want(200, "GET", pagesPath+"/"+ids["B"]+"/ancestors", "").column("id"), home+" "+ids["A1"]+" "+ids["A11"])
	equal(t, "nearest ancestors", c.want(200, "GET", pagesPath+"/"+ids["B"]+"/ancestors?limit=2", "").column("id"), ids["A1"]+" "+ids["A11"])
	equal(t, "no ancestors", c.want(200, "GET", pagesPath+"/"+home+"/ancestors", "").column("id"), "")
	c.want(404, "GET", pagesPath+"/999/ancestors", "")

	first := c.want(200, "GET", pagesPath+"/"+home+"/direct-children?limit=1", "")
	equal(t, "first child", first.column("title"), "A")
	second := c.want(200, "GET", first.at("_links", "next").(string), "")
	equal(t, "second child", second.column("title"), "A1")
	_, more := second.at("_links").(map[string]any)["next"]
	equal(t, "more children", more, false)

	// Moving to the same spot again and again uses up the gap there.
	for range 25 {
		c.move(204, ids["C"], home, ids["A"])
		c.move(204, ids["B"], home, ids["A"])
	}
	is("Home(A(A2) B C A1(A11))")

	// Deleting a page moves its children to where it was.
	c.want(204, "DELETE", pagesPath+"/"+ids["A"], "")
	is("Home(A2 B C A1(A11))")
	c.want(204, "DELETE", pagesPath+"/"+ids["B"], "")
	c.want(400, "DELETE", pagesPath+"/"+home, "")
	c.want(400, "DELETE", pagesPath+"/"+ids["B"], "")
	equal(t, "status", c.want(200, "GET", pagesPath+"/"+ids["B"], "").at("status"), "trashed")
	c.move(400, ids["B"], home, "")
	c.want(400, "PUT", pagesPath+"/"+ids["B"]+"/title", `{"status":"current","title":"New"}`)
	c.addPage(space, "", "B") // its title is free again
}

func TestMovesAtOnce(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	space := c.addSpace("WORK", "Home")
	a, b := c.addPage(space, "", "A"), c.addPage(space, "", "B")
	for range 20 {
		var wg sync.WaitGroup
		for _, o := range [][2]string{{a, b}, {b, a}} {
			wg.Go(func() {
				req, _ := http.NewRequest("POST", s.url+ownPages+o[0]+"/move", strings.NewReader(`{"parentId":"`+o[1]+`","after":null}`))
				if res, err := c.http.Do(req); err == nil {
					_ = res.Body.Close()
				}
			})
		}
		wg.Wait()
		tree := c.outline(space, "")
		if tree != "Home(A(B))" && tree != "Home(B(A))" {
			t.Fatalf("the tree is %s", tree)
		}
		c.move(204, a, c.home(space), "")
		c.move(204, b, c.home(space), "")
	}
}

func TestDeleteForGood(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := mei.addSpace("WORK", "Home")
	id := mei.addPage(space, "", "A")
	purge := pagesPath + "/" + id + "?purge=true"
	mei.want(400, "DELETE", purge, "")
	kim.want(204, "DELETE", pagesPath+"/"+id, "")
	kim.want(403, "DELETE", purge, "")
	mei.want(204, "DELETE", purge, "")
	mei.want(404, "GET", pagesPath+"/"+id, "")
	mei.want(404, "DELETE", purge, "")
}

func TestListPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	space, other := c.addSpace("WORK", "Home"), c.addSpace("SHOP", "Shop")
	b, a := c.addPage(space, "", "B"), c.addPage(space, "", "A")
	c.addPage(other, "", "C")
	gone := c.addPage(space, "", "Gone")
	c.want(204, "DELETE", pagesPath+"/"+gone, "")
	c.want(200, "PUT", pagesPath+"/"+b+"/title", `{"status":"current","title":"D"}`)
	// Pages from one import can have the same time.
	s.exec("UPDATE pages SET created_at = '2026-01-01 10:00:00.123456+00'")

	inSpace := spacesPath + "/" + space + "/pages"
	for path, want := range map[string]string{
		pagesPath:                                                 "Home Shop D A C",
		pagesPath + "?sort=-id":                                   "C A D Shop Home",
		pagesPath + "?sort=title":                                 "A C D Home Shop",
		pagesPath + "?sort=-title":                                "Shop Home D C A",
		pagesPath + "?sort=created-date":                          "Home Shop D A C",
		pagesPath + "?sort=-created-date":                         "C A D Shop Home",
		pagesPath + "?sort=modified-date":                         "Home Shop A C D",
		pagesPath + "?title=A":                                    "A",
		pagesPath + "?title=":                                     "",
		pagesPath + "?status=trashed":                             "Gone",
		pagesPath + "?status=trashed,current&space-id=" + space:   "Home D A Gone",
		pagesPath + "?id=" + a + "," + b + "&body-format=storage": "D A",
		inSpace:                 "Home D A",
		inSpace + "?depth=root": "Home",
	} {
		equal(t, path, c.want(200, "GET", path, "").column("title"), want)
		join := "?"
		if strings.Contains(path, "?") {
			join = "&"
		}
		var parts []string
		for next := path + join + "limit=2"; next != ""; {
			part := c.want(200, "GET", next, "")
			if titles := part.column("title"); titles != "" {
				parts = append(parts, titles)
			}
			next, _ = part.at("_links").(map[string]any)["next"].(string)
		}
		equal(t, "parts of "+path, strings.Join(parts, " "), want)
	}
	c.want(404, "GET", spacesPath+"/999/pages", "")
	for _, query := range []string{"status=gone", "sort=owner", "body-format=atlas_doc_format", "subtype=live", "sort=created-date&cursor=eyJzIjoiY3JlYXRlZC1kYXRlIiwidiI6IngiLCJpIjoxfQ"} {
		c.want(400, "GET", pagesPath+"?"+query, "")
	}
}

func TestCopyPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	space := c.addSpace("WORK", "Home")
	a := c.addPage(space, "", "A")
	b := c.addPage(space, a, "B")
	c.addPage(space, b, "C")
	c.addPage(space, a, "N: B") // the title that a copy of B would get
	one := ada.want(201, "POST", ownPages+a+"/copy", `{"parentId":null,"title":"Alone"}`)
	equal(t, "author", one.at("authorId"), s.ada)
	equal(t, "version", one.at("version", "number"), 1.0)
	equal(t, "text", c.storage(one.at("id").(string)), "<p>Text</p>")
	// Into itself: only what was there before is copied.
	c.want(201, "POST", ownPages+a+"/copy", `{"parentId":"`+b+`","title":"N","withChildren":true}`)
	equal(t, "tree", c.outline(space, ""), "Home(A(B(C N(N: B (2)(N: C) N: N: B)) N: B)) Alone")
	c.want(400, "POST", ownPages+a+"/copy", `{"parentId":null,"title":"A"}`)
	c.want(400, "POST", ownPages+a+"/copy", `{"parentId":"999","title":"Z"}`)
	c.want(404, "POST", ownPages+"999/copy", `{"parentId":null,"title":"Z"}`)

	long := c.addPage(space, "", strings.Repeat("ü", 255))
	c.addPage(space, long, strings.Repeat("ä", 255))
	c.want(201, "POST", ownPages+long+"/copy", `{"parentId":null,"title":"`+strings.Repeat("ö", 255)+`","withChildren":true}`)
}

func TestHomePage(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	space, other := c.addSpace("WORK", "Home"), c.addSpace("SHOP", "Shop")
	id := c.addPage(space, "", "A")
	c.want(400, "PUT", ownSpaces+space, `{"homepageId":"`+c.home(other)+`"}`)
	before := c.home(space)
	equal(t, "home page", c.want(200, "PUT", ownSpaces+space, `{"homepageId":"`+id+`"}`).at("homepageId"), id)
	c.want(204, "DELETE", pagesPath+"/"+before, "")
	equal(t, "tree", c.outline(space, ""), "A")
}

// A space from before there were pages gets a home page.
func TestSpacesFromBeforePages(t *testing.T) {
	t.Parallel()
	db := storetest.New(t)
	run := func(sql string) {
		t.Helper()
		if _, err := db.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	run("ALTER TABLE spaces DROP homepage_id; DROP FUNCTION hidden_pages, page_admits; DROP FUNCTION all_rights; DROP TABLE imported_pages, imported_spaces, imported_people, page_restrictions, page_drafts, page_versions, pages")
	run("INSERT INTO users (email, name) VALUES ('a@example.com', 'A')")
	run("INSERT INTO spaces (key, name, author_id, owner_id) SELECT 'K', 'Old', id, id FROM users")
	sql, err := fs.ReadFile(os.DirFS("../store/migrations"), "0003_pages.sql")
	if err != nil {
		t.Fatal(err)
	}
	run(string(sql))
	var title, document string
	err = db.QueryRow(t.Context(), `SELECT v.title, v.document::text FROM spaces s JOIN pages p ON p.id = s.homepage_id AND p.space_id = s.id
		JOIN page_versions v ON v.page_id = p.id AND v.number = p.version`).Scan(&title, &document)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "title", title, "Old")
	equal(t, "document", document, `{"type": "doc"}`)
}

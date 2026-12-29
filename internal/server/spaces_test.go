package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	spacesPath = "/wiki/api/v2/spaces"
	ownSpaces  = "/api/sophidora/1/spaces/"
	bulkPath   = "/wiki/api/v2/users-bulk"
	peoplePath = "/api/sophidora/1/people"
)

// addSpace creates a space and returns its id.
func (c *client) addSpace(key, name string) string {
	c.site.t.Helper()
	return c.want(201, "POST", spacesPath, fmt.Sprintf(`{"key":%q,"name":%q}`, key, name)).at("id").(string)
}

// column returns one field of every result, separated by spaces.
func (r reply) column(name string) string {
	r.t.Helper()
	var all []string
	for _, item := range r.at("results").([]any) {
		all = append(all, fmt.Sprint(item.(map[string]any)[name]))
	}
	return strings.Join(all, " ")
}

func TestSpaces(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	made := mei.want(201, "POST", spacesPath, `{"key":"Work","name":" Workshop ","description":{"representation":"plain","value":"Repairs"}}`)
	id := made.at("id").(string)
	for name, want := range map[string]any{"key": "Work", "name": "Workshop", "type": "global", "status": "current", "authorId": s.mei, "spaceOwnerId": s.mei, "homepageId": nil} {
		equal(t, name, made.at(name), want)
	}
	equal(t, "link", made.at("_links", "webui"), "/spaces/Work")
	equal(t, "base", made.at("_links", "base"), s.url)

	got := s.signIn("ada@example.com").want(200, "GET", spacesPath+"/"+id+"?description-format=plain", "")
	equal(t, "description", got.at("description", "plain", "value"), "Repairs")
	_, sent := mei.want(200, "GET", spacesPath+"/"+id, "").at("description").(map[string]any)["plain"]
	equal(t, "description without asking", sent, false)

	for body, field := range map[string]string{
		`{"key":"WORK","name":"Again"}`:                         "key",
		`{"key":"","name":"x"}`:                                 "key",
		`{"key":"my-team","name":"x"}`:                          "key",
		`{"key":"é","name":"x"}`:                                "key",
		`{"key":"` + strings.Repeat("a", 256) + `","name":"x"}`: "key",
		`{"key":"A","name":"  "}`:                               "name",
		`{"key":"A","name":"` + strings.Repeat("a", 201) + `"}`: "name",
		`{"key":"A","name":"x","createPrivateSpace":true}`:      "createPrivateSpace",
		`{"key":"A","name":"x","description":{"representation":"storage","value":"<p>x</p>"}}`: "description",
		`{"key":"A","name":"x","alias":"b"}`:                                                   "alias",
	} {
		if mei.want(400, "POST", spacesPath, body).at("error", "fields", field) == nil {
			t.Errorf("%.80s: no message for %s", body, field)
		}
	}
	mei.addSpace(strings.Repeat("a", 255), strings.Repeat("ü", 200))

	mei.want(404, "GET", spacesPath+"/999", "")
	mei.want(400, "GET", spacesPath+"/abc", "")
	mei.want(400, "GET", spacesPath+"/"+id+"?description-format=view", "")
	nobody := s.anonymous()
	nobody.want(401, "GET", spacesPath, "")
	nobody.want(401, "GET", spacesPath+"/"+id, "")
	nobody.want(401, "POST", spacesPath, `{"key":"A","name":"x"}`)
	nobody.want(401, "PUT", ownSpaces+id, `{}`)
}

func TestListSpaces(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	equal(t, "no spaces", len(c.want(200, "GET", spacesPath, "").at("results").([]any)), 0)
	ids := map[string]string{}
	// Three names are the same in lower case, so that only the id orders them.
	for _, o := range [][2]string{{"D", "same"}, {"b", "Same"}, {"A", "zoo"}, {"c", "SAME"}, {"E", "Alpha"}} {
		ids[o[0]] = c.addSpace(o[0], o[1])
	}
	c.want(200, "PUT", ownSpaces+ids["E"], `{"status":"archived"}`)

	for query, want := range map[string]string{
		"":                                     "D b A c E",
		"?sort=-id":                            "E c A b D",
		"?sort=key":                            "A b c D E",
		"?sort=-key":                           "E D c b A",
		"?sort=name":                           "E D b c A",
		"?sort=-name":                          "A c b D E",
		"?status=current":                      "D b A c",
		"?status=archived":                     "E",
		"?keys=a,B":                            "b A",
		"?keys=a&keys=e":                       "A E",
		"?keys=":                               "",
		"?type=personal":                       "",
		"?ids=" + ids["c"] + "," + ids["D"]:    "D c",
		"?keys=D,E&status=current&type=global": "D",
	} {
		equal(t, "GET "+query, c.want(200, "GET", spacesPath+query, "").column("key"), want)
		// The same list, two at a time.
		join := "?"
		if query != "" {
			join = query + "&"
		}
		var parts []string
		for next := spacesPath + join + "limit=2"; next != ""; {
			part := c.want(200, "GET", next, "")
			if keys := part.column("key"); keys != "" {
				parts = append(parts, keys)
			}
			next, _ = part.at("_links").(map[string]any)["next"].(string)
		}
		equal(t, "parts of "+query, strings.Join(parts, " "), want)
	}

	first := c.want(200, "GET", spacesPath+"?limit=2&sort=name", "")
	next := first.at("_links", "next").(string)
	c.want(400, "GET", strings.Replace(next, "sort=name", "sort=key", 1), "")
	for _, query := range []string{"limit=0", "limit=251", "limit=x", "sort=owner", "status=x", "ids=x", "ids=", "ids=01", "cursor=x", "cursor=", "labels=a", "sort=id&sort=key", "%zz"} {
		c.want(400, "GET", spacesPath+"?"+query, "")
	}

	req, _ := http.NewRequest("GET", s.url+spacesPath+"?limit=2&sort=name", nil)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	equal(t, "Link", res.Header.Get("Link"), "<"+next+`>; rel="next"`)
}

func TestUpdateSpace(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, other := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	id := mei.addSpace("WORK", "Workshop")

	other.want(403, "PUT", ownSpaces+id, `{"name":"Mine"}`)
	other.want(404, "PUT", ownSpaces+"999", `{"name":"Mine"}`)
	changed := mei.want(200, "PUT", ownSpaces+id, `{"name":"Bench","description":"Tools"}`)
	equal(t, "name", changed.at("name"), "Bench")
	equal(t, "archived by an administrator", ada.want(200, "PUT", ownSpaces+id, `{"status":"archived"}`).at("status"), "archived")
	now := mei.want(200, "GET", spacesPath+"/"+id+"?description-format=plain", "")
	equal(t, "name is kept", now.at("name"), "Bench")
	equal(t, "description is kept", now.at("description", "plain", "value"), "Tools")

	s.exec("UPDATE users SET active = false WHERE email = 'ada@example.com'")
	for body, field := range map[string]string{
		`{"name":" "}`:                                        "name",
		`{"status":"gone"}`:                                   "status",
		`{"homepageId":"1"}`:                                  "homepageId",
		`{"spaceOwnerId":"nobody"}`:                           "spaceOwnerId",
		`{"spaceOwnerId":"` + s.ada + `"}`:                    "spaceOwnerId",
		`{"description":"` + strings.Repeat("a", 5001) + `"}`: "description",
	} {
		if mei.want(400, "PUT", ownSpaces+id, body).at("error", "fields", field) == nil {
			t.Errorf("%.80s: no message for %s", body, field)
		}
	}

	// Who gives a space away can't change it any more.
	equal(t, "owner", mei.want(200, "PUT", ownSpaces+id, `{"spaceOwnerId":"`+kim+`"}`).at("spaceOwnerId"), kim)
	mei.want(403, "PUT", ownSpaces+id, `{"name":"Back"}`)
	other.want(200, "PUT", ownSpaces+id, `{"status":"current"}`)
}

func TestPeople(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim 100%_", false)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	equal(t, "everyone", mei.want(200, "GET", peoplePath, "").column("name"), "Ada Bello Kim 100%_ Mei Tanaka")
	equal(t, "part of a name", mei.want(200, "GET", peoplePath+"?query=TAN", "").column("id"), s.mei)
	equal(t, "wildcards are text", mei.want(200, "GET", peoplePath+"?query=%25_", "").column("name"), "Kim 100%_")
	equal(t, "limit", mei.want(200, "GET", peoplePath+"?limit=1", "").column("name"), "Ada Bello")
	mei.want(400, "GET", peoplePath+"?limit=101", "")
	mei.want(400, "GET", peoplePath+"?query="+strings.Repeat("a", 201), "")

	both := fmt.Sprintf(`{"accountIds":[%q,%q,"nobody"]}`, s.ada, s.mei)
	equal(t, "own address only", mei.want(200, "POST", bulkPath, both).column("email"), " mei@example.com")
	equal(t, "for an administrator", ada.want(200, "POST", bulkPath, both).column("email"), "ada@example.com mei@example.com")
	mei.want(400, "POST", bulkPath, `{"accountIds":[]}`)

	// Someone who left can't be chosen, but is still named.
	s.exec("UPDATE users SET active = false WHERE email = 'ada@example.com'")
	equal(t, "choices", mei.want(200, "GET", peoplePath+"?query=ada", "").column("name"), "")
	left := mei.want(200, "POST", bulkPath, both)
	equal(t, "names", left.column("displayName"), "Ada Bello Mei Tanaka")
	equal(t, "status", left.column("accountStatus"), "inactive active")
	s.anonymous().want(401, "GET", peoplePath, "")
	s.anonymous().want(401, "POST", bulkPath, both)
}

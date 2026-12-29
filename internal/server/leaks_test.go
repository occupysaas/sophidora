package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// secret is in everything on the pages that others may not see. Nothing that the
// server answers has it by itself.
const secret = "zebra"

var repeated = regexp.MustCompile(`"cqlQuery":"(?:[^"\\]|\\.)*"`)

// quiet are the operations that never have anything from a page or space, or only
// what the person did themselves.
var quiet = []string{
	"/healthz", "/api/sophidora/1/session", "/api/sophidora/1/tokens", "/api/sophidora/1/sign-in", "/api/sophidora/1/oidc/start",
	"/api/sophidora/1/oidc/callback", "/api/sophidora/1/oidc/signed-out", "/api/sophidora/1/gidora/status", "/api/sophidora/1/gidora/connect", "/api/sophidora/1/gidora/callback",
	"/api/sophidora/1/spaces/{id}/rights", "/api/sophidora/1/spaces/{id}/permissions",
	"/api/sophidora/1/groups", "/api/sophidora/1/groups/{id}/members", "/api/sophidora/1/imported-people", "/api/sophidora/1/imports", "/api/sophidora/1/people",
	"/api/sophidora/1/notifications/count", "/api/sophidora/1/notification-settings", "/api/sophidora/1/pages/{id}/watch", "/api/sophidora/1/spaces/{id}/watch",
	"/wiki/rest/api/user/current", "/wiki/api/v2/pages/{id}/ancestors", "/api/sophidora/1/pages/{id}/restrictions",
	"/wiki/rest/api/content/{id}/restriction", "/wiki/rest/api/content/{id}/restriction/byOperation",
}

// TestNothingHiddenLeaks asks every operation that reads for everything there is.
// Unlike the tests of single operations, it also finds a leak that nobody thought of.
func TestNothingHiddenLeaks(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	owner, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	doc := func(text string) string {
		return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"},` + mentionOf(strings.ReplaceAll(kimID, "-", "")) + `]}]}`
	}
	// fill puts the secret everywhere below parent. Kim still sees it, works on it
	// and hears of it, which leaves traces of its own.
	fill := func(space, parent, name string) string {
		page := owner.addPage(space, parent, secret+" "+name)
		path := v2Path + "/pages/" + page
		for n := 1; n < 3; n++ {
			owner.want(200, "PUT", ownPages+page+"/document", `{"basedOn":`+strconv.Itoa(n)+`,"title":"`+secret+" "+name+`","message":"`+secret+`","document":`+doc(secret)+`}`)
		}
		owner.upload(201, page, secret+".txt", secret, secret)
		owner.upload(201, page, secret+".txt", secret+" again", secret)
		file := kim.upload(201, page, secret+"-kim.txt", secret, secret).at("id").(string)
		owner.want(200, "POST", v2Path+"/attachments/"+file+"/properties", `{"key":"`+secret+`","value":"`+secret+`"}`)
		owner.want(200, "POST", path+"/properties", `{"key":"`+secret+`","value":"`+secret+`"}`)
		owner.want(200, "POST", restPage+page+"/label", `{"prefix":"global","name":"`+secret+`"}`)
		for _, c := range []*client{owner, kim} {
			first := c.want(201, "POST", v2Path+"/footer-comments", `{"pageId":"`+page+`","body":{"representation":"storage","value":"<p>`+secret+`</p>"}}`).at("id").(string)
			c.want(201, "POST", v2Path+"/footer-comments", `{"parentCommentId":"`+first+`","body":{"representation":"storage","value":"<p>`+secret+`</p>"}}`)
			c.want(200, "PUT", ownPages+page+"/draft", `{"basedOn":3,"title":"`+secret+`","document":`+doc(secret)+`}`)
			inline := c.want(201, "POST", v2Path+"/inline-comments", `{"pageId":"`+page+`","body":{"representation":"storage","value":"<p>`+secret+`</p>"},"inlineCommentProperties":{"textSelection":"`+secret+`","textSelectionMatchCount":1,"textSelectionMatchIndex":0}}`).at("id").(string)
			c.want(201, "POST", v2Path+"/inline-comments", `{"parentCommentId":"`+inline+`","body":{"representation":"storage","value":"<p>`+secret+`</p>"}}`)
		}
		kim.want(200, "PUT", ownPages+page+"/watch", `{"watching":true}`)
		return page
	}
	work := owner.addSpace("WORK", "Workshop")
	above := owner.addPage(work, "", secret+" above")
	below := fill(work, above, "below")
	gone := fill(work, above, "gone")
	other := owner.addSpace("OTHER", secret)
	fill(other, "", "other")
	owner.want(201, "POST", "/api/sophidora/1/templates", `{"name":"`+secret+`","spaceId":"`+other+`","document":`+doc(secret)+`}`)
	// An open page that leads to the hidden ones, with their titles gone from it.
	open := owner.want(200, "POST", pagesPath, `{"spaceId":"`+work+`","title":"Open","body":{"representation":"storage","value":`+
		quoted(`<p><ac:link><ri:page ri:content-title="Before" /></ac:link></p>`)+`}}`).at("id").(string)
	owner.want(200, "POST", pagesPath, `{"spaceId":"`+work+`","parentId":"`+above+`","title":"`+secret+` leads","body":{"representation":"storage","value":`+
		quoted(`<p><ac:link><ri:page ri:content-title="Open" /></ac:link></p>`)+`}}`)
	owner.want(200, "PUT", ownPages+below+"/document", `{"basedOn":3,"title":"Before","document":`+doc(secret)+`}`)
	owner.want(200, "PUT", ownPages+below+"/document", `{"basedOn":4,"title":"`+secret+` below","document":`+doc(secret)+`}`)
	s.index()
	owner.want(204, "POST", ownPages+gone+"/remove", `{"to":"trashed","below":false}`)

	data, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	label := owner.want(200, "GET", v2Path+"/labels", "").at("results", 0, "id").(string)
	queries := []string{"", "status=trashed", "body-format=storage", "query=" + secret, "cql=" + url.QueryEscape(`text ~ "`+secret+`"`),
		"cql=" + url.QueryEscape(`label = "`+secret+`" or creator = currentUser() or type = attachment`), "description-format=plain", "sort=-id", "spaceId=" + other, "spaceId=" + work,
		"parentId=" + above, "name=" + secret + ".txt", "title=" + secret + "+below&body-format=storage", "label=" + secret, "status=archived", "body-format=storage&version=2", "query=e", "excerpt=highlight&cql=type=page"}
	// ask returns the operations whose answers have the secret, with an example.
	ask := func(c *client) map[string]string {
		found := map[string]string{}
		client := *c.http
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		var ids []string
		for n := 1; n <= 26; n++ {
			ids = append(ids, strconv.Itoa(n))
		}
		ids = append(ids, label, "OTHER")
		for path, operations := range contract.Paths {
			if operations["get"] == nil {
				continue
			}
			var addresses []string
			parts := strings.Count(path, "{")
			for _, id := range ids {
				first := replaceOne(path, id)
				if parts < 2 {
					addresses = append(addresses, first)
					continue
				}
				for _, second := range ids[:8] {
					addresses = append(addresses, replaceOne(first, second))
				}
			}
			slices.Sort(addresses)
			for _, address := range slices.Compact(addresses) {
				for _, query := range queries {
					// Only what the operation takes. Anything else is refused.
					if name, _, _ := strings.Cut(query, "="); name != "" && !strings.Contains(string(operations["get"]), `"`+name+`"`) {
						continue
					}
					res, err := client.Get(s.url + address + "?" + query)
					if err != nil {
						t.Fatal(err)
					}
					body, _ := io.ReadAll(res.Body)
					_ = res.Body.Close()
					// The compatible search repeats the question.
					text := repeated.ReplaceAllString(string(body), "")
					switch {
					case res.StatusCode >= 400: // a wrong parameter may be named with its value
					case res.StatusCode >= 300 && strings.Contains(path, "/download"), strings.Contains(strings.ToLower(text), secret), strings.Contains(res.Header.Get("Content-Disposition"), secret):
						found[path] = address + "?" + query
					}
				}
			}
		}
		return found
	}

	seen := ask(owner)
	for path, operations := range contract.Paths {
		if operations["get"] != nil && seen[path] == "" && !slices.Contains(quiet, path) {
			t.Errorf("GET %s never showed the owner anything, so this test doesn't check it", path)
		}
	}
	owner.restrict(above, "view")
	owner.allow(other, "everyone", "")
	for path, address := range ask(kim) {
		t.Errorf("GET %s shows what is hidden, such as %s", path, address)
	}
	kim.want(200, "GET", pagesPath+"/"+open, "")
}

func replaceOne(path, id string) string {
	start, end := strings.Index(path, "{"), strings.Index(path, "}")
	if start < 0 {
		return path
	}
	return path[:start] + id + path[end+1:]
}

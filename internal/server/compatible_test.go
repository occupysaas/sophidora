package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	v2Path   = "/wiki/api/v2"
	restPath = "/wiki/rest/api"
	restPage = restPath + "/content/"
)

// all goes through a list part by part.
func (c *client) all(path, name string) string {
	c.site.t.Helper()
	var all []string
	for n := 0; path != "" && n < 20; n++ {
		r := c.want(200, "GET", path, "")
		if text := r.column(name); text != "" {
			all = append(all, text)
		}
		path, _ = r.body.(map[string]any)["_links"].(map[string]any)["next"].(string)
	}
	return strings.Join(all, " ")
}

func TestCompatibleLabels(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work, shop := mei.addSpace("WORK", "Workshop"), mei.addSpace("SHOP", "Shop")
	brakes, tyres := mei.addPage(work, "", "Brakes"), mei.addPage(shop, "", "Tyres")

	r := mei.want(200, "POST", restPage+brakes+"/label", `[{"prefix":"global","name":"How-To"},{"prefix":"global","name":"a/b"}]`)
	equal(t, "added", r.column("name")+" "+fmt.Sprint(r.at("size")), "a/b how-to 2")
	equal(t, "one of them", mei.want(200, "POST", restPage+tyres+"/label", `{"prefix":"global","name":"how-to"}`).column("label"), "how-to")
	mei.want(200, "POST", restPage+tyres+"/label", ` [{"prefix":"global","name":"secret"}]`)

	id := r.at("results", 1, "id").(string)
	equal(t, "of a page", mei.all(v2Path+"/pages/"+brakes+"/labels?limit=1&sort=-name", "name"), "how-to a/b")
	equal(t, "the same id", mei.want(200, "GET", v2Path+"/pages/"+tyres+"/labels", "").at("results", 0, "id"), id)
	equal(t, "others have none", mei.all(v2Path+"/pages/"+brakes+"/labels?prefix=my", "name"), "")
	equal(t, "of all", mei.all(v2Path+"/labels?limit=2", "name"), "a/b how-to secret")
	equal(t, "by id", mei.all(v2Path+"/labels?prefix=my,global&label-id="+id, "name"), "how-to")
	equal(t, "pages", mei.all(v2Path+"/labels/"+id+"/pages?limit=1&sort=-title", "title"), "Tyres Brakes")
	equal(t, "in a space", mei.all(v2Path+"/labels/"+id+"/pages?space-id="+work, "title"), "Brakes")
	mei.want(400, "GET", v2Path+"/labels/"+id+"/pages?title=x", "")
	mei.want(404, "GET", v2Path+"/labels/1/pages", "")

	secret := mei.want(200, "GET", v2Path+"/pages/"+tyres+"/labels", "").at("results", 1, "id").(string)
	mei.restrict(tyres, "view")
	equal(t, "hidden", kim.all(v2Path+"/labels", "name")+", "+kim.all(v2Path+"/labels/"+id+"/pages", "title"), "a/b how-to, Brakes")
	kim.want(404, "GET", v2Path+"/labels/"+secret+"/pages", "")

	for _, bad := range []string{`[]`, `{}`, `7`, `{"prefix":"my","name":"a"}`, `{"prefix":"global","name":"a b"}`, `[[1]]`} {
		mei.want(400, "POST", restPage+brakes+"/label", bad)
	}
	mei.want(204, "DELETE", restPage+brakes+"/label?name=a/b", "")
	mei.want(204, "DELETE", restPage+brakes+"/label/HOW-TO", "")
	mei.want(204, "DELETE", restPage+brakes+"/label/none", "")
	mei.want(400, "DELETE", restPage+brakes+"/label", "")
	equal(t, "removed", mei.all(v2Path+"/pages/"+brakes+"/labels", "name"), "")

	r = mei.want(400, "POST", restPage+brakes+"/label", `{"prefix":"global","name":""}`)
	equal(t, "an error of version 1", fmt.Sprint(r.at("statusCode"), " ", r.at("message")), "400 Some fields need another value. 0.name: A label has up to 255 characters, without spaces, commas and colons.")
	equal(t, "nothing there", fmt.Sprint(mei.want(404, "GET", restPath+"/nothing", "").at("statusCode")), "404")
}

func TestCompatibleFiles(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	page, other := mei.addPage(work, "", "Brakes"), mei.addPage(work, "", "Tyres")
	minor := func(name, content, comment string) string {
		return "--form\r\nContent-Disposition: form-data; name=\"minorEdit\"\r\n\r\ntrue\r\n" + form(name, content, comment)
	}
	files := restPage + page + "/child/attachment"

	r := mei.want(200, "POST", files, minor("a.txt", "One", "First"))
	id := r.at("results", 0, "id").(string)
	equal(t, "added", fmt.Sprint(r.at("results", 0, "title"), r.at("results", 0, "version", "number"), r.at("results", 0, "extensions", "comment"), r.at("size")), "a.txt1First1")
	mei.want(400, "POST", files, minor("a.txt", "Two", ""))
	equal(t, "nothing stays of what was refused", fmt.Sprint(mei.want(200, "PUT", files, minor("a.txt", "Two", "")).at("results", 0, "version", "number")), "2")
	r = mei.want(200, "POST", files+"/att"+id+"/data?", minor("another name.txt", "Three", "Third"))
	equal(t, "keeps its name", fmt.Sprint(r.at("results", 0, "title"), r.at("results", 0, "version", "number")), "a.txt3")
	mei.want(404, "POST", restPage+other+"/child/attachment/"+id+"/data", minor("a.txt", "x", ""))
	mei.want(400, "POST", files+"?status=draft", minor("c.txt", "x", ""))
	mei.want(400, "POST", ownPages+page+"/attachments", minor("c.txt", "x", ""))
	mei.want(400, "POST", files+"/x/data", minor("c.txt", "x", ""))

	// What is known about a file. Its contents decide whether it is a picture.
	about := func(status int, more string) reply {
		return mei.want(status, "PUT", files+"/att"+id, `{"id":"`+id+`","type":"attachment","version":{"number":4}`+more+`}`)
	}
	r = about(200, `,"title":"a.txt","status":"current","metadata":{"mediaType":"text/csv","comment":"New"}`)
	equal(t, "described", fmt.Sprint(r.at("extensions", "mediaType"), r.at("extensions", "comment"), r.at("version", "number")), "text/csvNew3")
	equal(t, "nothing given", fmt.Sprint(about(200, "").at("extensions", "comment")), "New")
	for _, more := range []string{`,"title":"b.txt"`, `,"metadata":{"mediaType":"image/png"}`, `,"metadata":{"mediaType":"x"}`, `,"status":"trashed"`, `,"container":{"id":"` + other + `"}`, `,"metadata":{"comment":"` + strings.Repeat("x", 1001) + `"}`} {
		about(400, more)
	}
	mei.want(409, "PUT", files+"/"+id, `{"id":"`+id+`","type":"attachment","version":{"number":2}}`)
	mei.want(400, "PUT", files+"/"+id, `{"id":"99","type":"attachment","version":{"number":3}}`)
	mei.want(404, "PUT", restPage+other+"/child/attachment/"+id, `{"id":"`+id+`","type":"attachment","version":{"number":3}}`)

	res, text := mei.fetch(files + "/att" + id + "/download")
	equal(t, "contents", fmt.Sprint(res.StatusCode, text), "200Three")
	_, text = mei.fetch(files + "/" + id + "/download?version=1")
	equal(t, "older contents", text, "One")
	mei.want(404, "GET", restPage+other+"/child/attachment/"+id+"/download", "")
	mei.want(404, "GET", files+"/"+id+"/download?version=9", "")

	versions := v2Path + "/attachments/att" + id + "/versions"
	equal(t, "versions", mei.all(versions+"?limit=2", "number")+", "+mei.all(versions+"?limit=2&sort=modified-date", "number"), "3 2 1, 1 2 3")
	r = mei.want(200, "GET", versions+"/2", "")
	equal(t, "between", fmt.Sprint(r.at("prevVersion"), r.at("number"), r.at("nextVersion")), "1 2 3")
	mei.want(404, "GET", versions+"/4", "")
	mei.want(400, "GET", versions+"/0", "")
	mei.want(200, "GET", v2Path+"/attachments/att"+id, "")

	mei.upload(201, other, "b.txt", "x", "")
	equal(t, "of all pages", mei.all(v2Path+"/attachments?limit=1&sort=-created-date", "title"), "b.txt a.txt")
	equal(t, "by name", mei.all(v2Path+"/attachments?filename=b.txt", "title"), "b.txt")
	mei.restrict(page, "view")
	equal(t, "hidden", kim.all(v2Path+"/attachments", "title"), "b.txt")
	kim.want(404, "GET", versions, "")
	kim.want(404, "GET", files+"/"+id+"/download", "")
	equal(t, "no more than for a missing one", fmt.Sprint(kim.want(404, "GET", versions+"/1", "").body), fmt.Sprint(kim.want(404, "GET", v2Path+"/attachments/999/versions/1", "").body))
	mei.want(204, "DELETE", v2Path+"/attachments/"+id, "")
	mei.want(404, "GET", files+"/"+id+"/download", "")
	mei.want(404, "POST", files+"/"+id+"/data", minor("a.txt", "x", ""))
}

func TestProperties(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work := mei.addSpace("WORK", "Workshop")
	page, other := mei.addPage(work, "", "Brakes"), mei.addPage(work, "", "Tyres")
	path := v2Path + "/pages/" + page + "/properties"

	r := mei.want(200, "POST", path, `{"key":"sync","value":{"b":[1,2.50],"a":"é"}}`)
	id := r.at("id").(string)
	equal(t, "made", fmt.Sprint(r.at("version", "number"), r.at("value", "a")), "1é")
	_, text := mei.fetch(path + "/" + id)
	equal(t, "exactly as it was sent", strings.Contains(text, `"value":{"b":[1,2.50],"a":"é"}`), true)
	for _, value := range []string{`null`, `false`, `"x"`, `[]`} {
		mei.want(200, "POST", path, `{"key":`+fmt.Sprintf("%q", "k"+value)+`,"value":`+value+`}`)
	}
	equal(t, "sorted", mei.all(path+"?limit=2&sort=-key", "key"), `sync knull kfalse k[] k"x"`)
	equal(t, "one", mei.all(path+"?key=sync", "id"), id)
	equal(t, "keys keep their letters", mei.all(path+"?key=Sync", "id"), "")

	r = mei.want(200, "PUT", path+"/"+id, `{"key":"sync","value":7,"version":{"number":2,"message":"Again"}}`)
	equal(t, "changed", fmt.Sprint(r.at("value"), r.at("version", "number"), r.at("version", "message")), "7 2Again")
	mei.want(409, "PUT", path+"/"+id, `{"key":"sync","value":7,"version":{"number":2}}`)
	mei.want(400, "PUT", path+"/"+id, `{"key":"other","value":7,"version":{"number":3}}`)
	mei.want(404, "GET", v2Path+"/pages/"+other+"/properties/"+id, "")
	mei.want(404, "PUT", v2Path+"/pages/"+other+"/properties/"+id, `{"key":"sync","value":7,"version":{"number":3}}`)
	mei.want(404, "DELETE", v2Path+"/pages/"+other+"/properties/"+id, "")
	for _, bad := range []string{`{"key":"sync","value":1}`, `{"key":"","value":1}`, `{"key":"x"}`, `{"key":"x","value":1,"more":1}`, `{"key":"x","value":"` + strings.Repeat("x", 64<<10) + `"}`, "{\"key\":\"x\",\"value\":\"\xff\"}"} {
		mei.want(400, "POST", path, bad)
	}
	mei.want(204, "DELETE", path+"/"+id, "")
	mei.want(404, "GET", path+"/"+id, "")
	s.exec("INSERT INTO page_properties (page_id, key, value, author_id) SELECT $1, 'n' || n, '1', author_id FROM pages, generate_series(1, 96) n WHERE id = $1", page)
	mei.want(400, "POST", path, `{"key":"one more","value":1}`)
}

func TestFileProperties(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	page := mei.addPage(work, "", "Brakes")
	of := func(name string) string {
		return v2Path + "/attachments/att" + mei.upload(201, page, name, "x", "").at("id").(string) + "/properties"
	}
	one, two, whole := of("a.txt"), of("b.txt"), v2Path+"/pages/"+page+"/properties"
	// The page and each of its files have their own.
	var ids []string
	for _, path := range []string{one, two, whole} {
		ids = append(ids, mei.want(200, "POST", path, `{"key":"sync","value":null}`).at("id").(string))
		mei.want(400, "POST", path, `{"key":"sync","value":1}`)
	}
	for i, path := range []string{one, two, whole} {
		equal(t, "its own", mei.all(path, "id"), ids[i])
		mei.want(404, "GET", path+"/"+ids[(i+1)%3], "")
		mei.want(404, "DELETE", path+"/"+ids[(i+1)%3], "")
	}
	r := mei.want(200, "PUT", one+"/"+ids[0], `{"key":"sync","value":2,"version":{"number":2,"minorEdit":false,"createdAt":null}}`)
	equal(t, "changed", fmt.Sprint(r.at("value")), "2")
	mei.want(204, "DELETE", one+"/"+ids[0], "")
	equal(t, "the others stay", mei.all(two, "id")+mei.all(whole, "id"), ids[1]+ids[2])

	mei.restrict(page, "edit")
	equal(t, "seen", kim.all(two, "id"), ids[1])
	kim.want(403, "POST", two, `{"key":"x","value":1}`)
	mei.restrict(page, "view")
	kim.want(404, "GET", two, "")
}

// Some programs end addresses with a slash, and a redirect would lose the body.
func TestFinalSlash(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	work := mei.addSpace("WORK", "Workshop")
	r := mei.want(200, "POST", v2Path+"/pages/", `{"spaceId":"`+work+`","title":"Brakes","body":{"representation":"storage","value":"<p>x</p>"}}`)
	equal(t, "the text comes back", r.at("body", "storage", "value"), any("<p>x</p>"))
	mei.want(404, "GET", v2Path+"/pages//", "")
	// An encoded one is part of a name.
	page := r.at("id").(string)
	mei.want(200, "POST", restPage+page+"/label", `[{"prefix":"global","name":"a"},{"prefix":"global","name":"a/"}]`)
	mei.want(204, "DELETE", restPage+page+"/label/a%2F", "")
	equal(t, "the other label stays", mei.all(v2Path+"/pages/"+page+"/labels", "name"), "a")
}

func TestDescendants(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	top := mei.addPage(work, "", "Top")
	a, b := mei.addPage(work, top, "A"), mei.addPage(work, top, "B")
	mei.addPage(work, b, "B1")
	a1 := mei.addPage(work, a, "A1")
	mei.addPage(work, a1, "A1a")
	path := v2Path + "/pages/" + top + "/descendants"
	equal(t, "two levels", mei.all(path, "title"), "A B B1 A1")
	equal(t, "all, in parts", mei.all(path+"?depth=10&limit=1", "title"), "A B B1 A1 A1a")
	equal(t, "how far", mei.all(path+"?depth=3", "depth"), "1 1 2 2 3")
	mei.want(400, "GET", path+"?depth=11", "")
	mei.want(400, "GET", path+"?cursor=x", "")
	mei.restrict(a, "view")
	equal(t, "hidden, and what is below", kim.all(path+"?depth=10", "title"), "B B1")
}

func TestCompatibleSearch(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work, old := mei.addSpace("WORK", "Workshop"), mei.addSpace("OLD", "Old")
	brakes, tyres := mei.addPage(work, "", "Brakes"), mei.addPage(work, "", "Tyres")
	mei.addPage(old, "", "Old brakes")
	mei.save(200, tyres, 1, "Tyres", "Far from <the> brakes")
	mei.upload(201, brakes, "brakes.pdf", "x", "")
	s.exec("UPDATE spaces SET status = 'archived' WHERE id = $1", old)
	s.index()
	find := func(cql, more string) string { return restPath + "/search?cql=" + url.QueryEscape(cql) + more }

	r := mei.want(200, "GET", find(`text ~ brakes and type = page order by title desc`, ""), "")
	equal(t, "found", fmt.Sprint(r.column("title"), " ", r.at("totalSize"), r.at("size"), r.at("limit"), r.at("start")), "Tyres Brakes 2 2 25 0")
	equal(t, "excerpt", r.at("results", 0, "excerpt"), "Far from &lt;the&gt; brakes")
	equal(t, "content", fmt.Sprint(r.at("results", 0, "content", "id"), r.at("results", 0, "content", "space", "key"), r.at("results", 0, "content", "version", "number"), r.at("results", 0, "url")), tyres+"WORK2/pages/"+tyres)
	equal(t, "raw", mei.want(200, "GET", find("title = Tyres", "&excerpt=indexed_unescaped&expand=content.space,content.version"), "").at("results", 0, "excerpt"), "Far from <the> brakes")
	equal(t, "none", mei.want(200, "GET", find("title = Tyres", "&excerpt=none"), "").at("results", 0, "excerpt"), "")
	r = mei.want(200, "GET", find(`type = attachment`, ""), "")
	equal(t, "file", fmt.Sprint(r.column("title"), r.at("results", 0, "resultParentContainer", "title")), "brakes.pdfBrakes")
	_, text := mei.fetch(r.at("results", 0, "content", "_links", "download").(string))
	equal(t, "its contents", text, "x")

	equal(t, "in parts", mei.all(find(`text ~ brakes`, "&limit=1"), "title"), "Brakes brakes.pdf Tyres")
	equal(t, "from a place", mei.all(find(`text ~ brakes`, "&start=1&limit=1"), "title"), "brakes.pdf Tyres")
	equal(t, "only the number", fmt.Sprint(mei.want(200, "GET", find(`text ~ brakes`, "&limit=0"), "").at("totalSize")), "3")
	equal(t, "at most", fmt.Sprint(mei.want(200, "GET", find(`text ~ brakes`, "&limit=5000"), "").at("limit")), "100")
	equal(t, "archived spaces too", mei.all(find(`text ~ brakes order by title`, "&includeArchivedSpaces=true"), "title"), "Brakes brakes.pdf Old brakes Tyres")
	equal(t, "only those", mei.all(find(`text ~ brakes`, "&excludeCurrentSpaces=true"), "title"), "Old brakes")

	mei.want(400, "GET", restPath+"/search", "")
	for _, bad := range []string{"&expand=content.body.storage", "&cqlcontext=%7B%7D", "&prev=true", "&limit=-1", "&excerpt=x"} {
		mei.want(400, "GET", find("type = page", bad), "")
	}
	equal(t, "says where", strings.Contains(mei.want(400, "GET", find("macro = a", ""), "").at("message").(string), "Line 1, column 1"), true)

	mei.restrict(tyres, "view")
	r = kim.want(200, "GET", find(`text ~ brakes`, ""), "")
	equal(t, "hidden, also in the number", fmt.Sprint(r.column("title"), " ", r.at("totalSize")), "Brakes brakes.pdf 2")

	me := kim.want(200, "GET", restPath+"/user/current", "")
	equal(t, "who", fmt.Sprint(me.at("displayName"), me.at("email"), me.at("type")), "Kim Lindkim@example.comknown")
	s.anonymous().want(http.StatusUnauthorized, "GET", restPath+"/user/current", "")
}

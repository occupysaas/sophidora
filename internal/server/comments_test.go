package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const (
	footers = "/wiki/api/v2/footer-comments"
	inlines = "/wiki/api/v2/inline-comments"
	ownNote = "/api/sophidora/1/comments/"
)

func written(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":` + quoted(text) + `}]}]}`
}

// say adds a comment to a page. about can be a text that is there once.
func (c *client) say(status int, page, parent, about, text string) reply {
	c.site.t.Helper()
	body := map[string]any{"kind": "footer", "document": json.RawMessage(written(text))}
	if about != "" {
		body["kind"] = "inline"
		if parent == "" {
			body["selection"] = map[string]any{"text": about, "index": 0, "count": 1}
		}
	}
	if parent != "" {
		body["parentId"] = parent
	}
	data, _ := json.Marshal(body)
	return c.want(status, "POST", ownPages+page+"/comments", string(data))
}

// talk writes the threads on a page like "One(two three) Four", newest first.
func (c *client) talk(page, query string) string {
	c.site.t.Helper()
	word := func(v any) string {
		data, _ := json.Marshal(v)
		_, after, _ := strings.Cut(string(data), `"text":"`)
		text, _, _ := strings.Cut(after, `"`)
		return text
	}
	var out []string
	for _, v := range c.want(200, "GET", ownPages+page+"/comments"+query, "").at("results").([]any) {
		thread := v.(map[string]any)
		text := word(thread["comment"].(map[string]any)["document"])
		var replies []string
		for _, r := range thread["replies"].([]any) {
			replies = append(replies, word(r.(map[string]any)["document"]))
		}
		if len(replies) > 0 {
			text += "(" + strings.Join(replies, " ") + ")"
		}
		out = append(out, text)
	}
	return strings.Join(out, " ")
}

func TestComments(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("kim@example.com", "Kim Lind", false)
	mei, kim, ada := s.signIn("mei@example.com"), s.signIn("kim@example.com"), s.signIn("ada@example.com")
	page := mei.addPage(mei.addSpace("WORK", "Work"), "", "One")

	one := kim.say(201, page, "", "", "One")
	id := one.at("id").(string)
	equal(t, "author", one.at("authorName"), "Kim Lind")
	two := mei.say(201, page, id, "", "two").at("id").(string)
	three := kim.say(201, page, two, "", "three")
	equal(t, "a reply to a reply", fmt.Sprint(three.at("parentId"), three.at("threadId")), fmt.Sprint(two, id))
	mei.say(201, page, "", "", "Four")
	equal(t, "threads", mei.talk(page, ""), "Four One(two three)")
	equal(t, "one of them", mei.talk(page, "?comment="+two), "One(two three)")
	first := mei.want(200, "GET", ownPages+page+"/comments?limit=1", "")
	next := first.at("_links", "next").(string)
	equal(t, "second part", mei.talk(page, next[strings.Index(next, "?"):]), "One(two three)")
	equal(t, "replies after one", len(mei.want(200, "GET", ownNote+id+"/replies?after="+two, "").at("results").([]any)), 1)
	mei.say(400, page, "", "", " ")
	mei.say(404, page, "999", "", "x")
	mei.say(404, mei.addPage(mei.want(200, "GET", pagesPath+"/"+page, "").at("spaceId").(string), "", "Two"), id, "", "x")

	kim.want(200, "PUT", ownNote+id, `{"basedOn":1,"document":`+written("Uno")+`}`)
	kim.want(409, "PUT", ownNote+id, `{"basedOn":1,"document":`+written("Eins")+`}`)
	mei.want(403, "PUT", ownNote+id, `{"basedOn":2,"document":`+written("Eins")+`}`)
	kim.want(400, "PUT", ownNote+id, `{"basedOn":2,"document":{"type":"doc"}}`)
	equal(t, "changed", mei.talk(page, ""), "Four Uno(two three)")

	// Kim's has replies, and Mei owns the page.
	kim.want(403, "DELETE", footers+"/"+id, "")
	kim.want(403, "DELETE", footers+"/"+two, "")
	can := func(c *client, n int) string {
		r := c.want(200, "GET", ownPages+page+"/comments?comment="+id, "")
		return fmt.Sprint(r.at("results", 0, "replies", n, "canEdit"), r.at("results", 0, "replies", n, "canDelete"))
	}
	equal(t, "Kim's reply for Kim", can(kim, 1), "true true")
	equal(t, "Mei's reply for Kim", can(kim, 0), "false false")
	equal(t, "Kim's reply for Mei", can(mei, 1), "false true")
	kim.want(204, "DELETE", footers+"/"+three.at("id").(string), "")
	kim.want(404, "DELETE", inlines+"/"+id, "")
	ada.want(204, "DELETE", footers+"/"+id, "")
	equal(t, "left", mei.talk(page, ""), "Four")

	many := mei.say(201, page, "", "", "Many").at("id").(string)
	for range 21 {
		mei.say(201, page, many, "", "x")
	}
	thread := mei.want(200, "GET", ownPages+page+"/comments?comment="+many, "")
	equal(t, "more", fmt.Sprint(len(thread.at("results", 0, "replies").([]any)), thread.at("results", 0, "moreReplies")), "20 true")
	last := thread.at("results", 0, "replies", 19, "id").(string)
	rest := mei.want(200, "GET", ownNote+many+"/replies?after="+last, "")
	equal(t, "the rest", fmt.Sprint(len(rest.at("results").([]any)), rest.at("more")), "1 false")
	mei.want(204, "DELETE", pagesPath+"/"+page, "")
	mei.say(400, page, "", "", "x")
}

func TestCommentsOnText(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	page := mei.addPage(mei.addSpace("WORK", "Work"), "", "One")
	put := func(based int, text string) {
		t.Helper()
		mei.want(200, "PUT", ownPages+page+"/document", fmt.Sprintf(`{"basedOn":%d,"title":"One","document":%s}`, based, written(text)))
	}
	state := func() string {
		t.Helper()
		list := mei.want(200, "GET", pagesPath+"/"+page+"/inline-comments", "")
		return list.at("results", 0, "resolutionStatus").(string)
	}
	put(1, "Check the pads each month.")
	mei.say(409, page, "", "discs", "Where?")
	c := ada.say(201, page, "", "the pads", "Which?")
	id, marker := c.at("id").(string), c.at("marker").(string)
	equal(t, "version", mei.want(200, "GET", ownPages+page+"/document", "").at("version", "number"), 2.0)
	equal(t, "open on the page", mei.want(200, "GET", ownPages+page+"/document", "").at("comments", 0, "marker"), marker)
	mark := `<ac:inline-comment-marker ac:ref="` + marker + `">`
	has := func(want bool) {
		t.Helper()
		equal(t, "has the mark: "+mei.storage(page), strings.Contains(mei.storage(page), mark+"the pads</"), want)
	}
	has(true)
	// Someone who had the page open before publishes the text without the mark.
	put(2, "Check the pads each month.")
	has(true)
	put(3, "Look at the pads often.")
	has(true)
	equal(t, "state", state(), "open")
	put(4, "Look at the discs often.")
	has(false)
	equal(t, "without its text", state(), "dangling")
	equal(t, "not on the page", len(mei.want(200, "GET", ownPages+page+"/document", "").at("comments").([]any)), 0)
	equal(t, "still in the list", mei.talk(page, "?kind=inline&state=open"), "Which?")
	equal(t, "what it was about", mei.want(200, "GET", ownPages+page+"/comments", "").at("results", 0, "comment", "selection"), "the pads")
	mei.want(200, "PUT", pagesPath+"/"+page+"/title", `{"status":"current","title":"Uno"}`)
	mei.want(200, "POST", ownPages+page+"/versions/4/restore", "")
	has(true)
	equal(t, "restored", state(), "open")

	mei.say(201, page, id, "x", "These.")
	equal(t, "resolved", mei.want(200, "PUT", ownNote+id+"/resolution", `{"resolved":true}`).at("resolved"), true)
	equal(t, "status", state(), "resolved")
	equal(t, "none open", mei.talk(page, "?state=open"), "")
	equal(t, "resolved ones", mei.talk(page, "?state=resolved"), "Which?(These.)")
	mei.want(200, "PUT", ownNote+id+"/resolution", `{"resolved":false}`)
	equal(t, "status", state(), "reopened")
	ada.want(204, "DELETE", inlines+"/"+id, "")
	has(false)
	equal(t, "text", mei.storage(page), "<p>Look at the pads often.</p>")
}

// What programs for Confluence call.
func TestCommentsAPI(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	page := c.addPage(c.addSpace("WORK", "Work"), "", "One") // its text is "Text"
	body := func(more, text string) string {
		return `{` + more + `,"body":{"representation":"storage","value":"<p>` + text + `</p>"}}`
	}
	one := c.want(201, "POST", footers, body(`"pageId":"`+page+`"`, "One"))
	id := one.at("id").(string)
	equal(t, "text", one.at("body", "storage", "value"), "<p>One</p>")
	c.want(201, "POST", footers, body(`"parentCommentId":"`+id+`"`, "Two"))
	c.want(400, "POST", footers, body(`"pageId":"`+page+`","parentCommentId":"`+id+`"`, "Two"))
	c.want(400, "POST", footers, body(`"pageId":"`+page+`"`, ""))
	c.want(404, "POST", inlines, body(`"parentCommentId":"`+id+`"`, "Two"))
	equal(t, "top ones", len(c.want(200, "GET", pagesPath+"/"+page+"/footer-comments", "").at("results").([]any)), 1)
	equal(t, "replies", c.want(200, "GET", footers+"/"+id+"/children?body-format=storage", "").at("results", 0, "body", "storage", "value"), "<p>Two</p>")
	c.want(409, "PUT", footers+"/"+id, body(`"version":{"number":3}`, "Uno"))
	equal(t, "version", c.want(200, "PUT", footers+"/"+id, body(`"version":{"number":2,"message":"es"}`, "Uno")).at("version", "message"), "es")

	about := func(text string, count, index int) string {
		return fmt.Sprintf(`"pageId":%q,"inlineCommentProperties":{"textSelection":%q,"textSelectionMatchCount":%d,"textSelectionMatchIndex":%d}`, page, text, count, index)
	}
	c.want(400, "POST", inlines, body(about("Text", 2, 1), "x"))
	c.want(400, "POST", inlines, body(`"pageId":"`+page+`"`, "x"))
	in := c.want(201, "POST", inlines, body(about("t", 1, 0), "Why?"))
	equal(t, "selection", in.at("properties", "inlineOriginalSelection"), "t")
	path := inlines + "/" + in.at("id").(string)
	equal(t, "resolved", c.want(200, "PUT", path, `{"version":{"number":2},"resolved":true}`).at("resolutionStatus"), "resolved")
	equal(t, "by", c.want(200, "GET", path, "").at("resolutionLastModifierId"), strings.ReplaceAll(s.mei, "-", ""))
	list := pagesPath + "/" + page + "/inline-comments?resolution-status="
	equal(t, "open", len(c.want(200, "GET", list+"open,reopened,dangling", "").at("results").([]any)), 0)
	equal(t, "resolved", len(c.want(200, "GET", list+"resolved", "").at("results").([]any)), 1)
	c.want(400, "GET", list+"x", "")
}

func TestCommentsOnHiddenPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	owner, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := owner.addSpace("WORK", "Work")
	page := owner.addPage(space, "", "One")
	id := owner.say(201, page, "", "Text", "Why?").at("id").(string)
	document := `{"basedOn":1,"document":` + written("x") + `}`
	storage := `"body":{"representation":"storage","value":"x"}}`
	check := func(why string, read, write, change int) {
		t.Helper()
		for _, r := range [][3]string{{"GET", inlines + "/" + id, ""}, {"GET", inlines + "/" + id + "/children", ""}, {"GET", ownNote + id + "/replies", ""},
			{"POST", inlines, `{"parentCommentId":"` + id + `",` + storage}, {"PUT", ownNote + id + "/resolution", `{"resolved":false}`},
			{"PUT", ownNote + id, document}, {"PUT", inlines + "/" + id, `{"version":{"number":2},` + storage}, {"DELETE", inlines + "/" + id, ""}} {
			want := change
			switch {
			case r[0] == "GET":
				want = read
			case r[0] == "POST" || strings.HasSuffix(r[1], "/resolution"):
				if want = write; want == 201 && r[0] == "PUT" {
					want = 200
				}
			}
			got := other.want(want, r[0], r[1], r[2])
			if want == 404 {
				missing := other.want(404, r[0], strings.Replace(r[1], "omments/"+id, "omments/999", 1), strings.Replace(r[2], `Id":"`+id, `Id":"999`, 1))
				equal(t, r[0]+" "+r[1]+" "+why, fmt.Sprint(got.body), fmt.Sprint(missing.body))
			}
		}
	}
	owner.restrict(page, "view")
	check("on a hidden page", 404, 404, 404)
	owner.restrict(page, "none")
	owner.allow(space, "everyone", "")
	check("in a hidden space", 404, 404, 404)
	owner.allow(space, "person", kim, "view", "edit", "create", "delete")
	check("without the right to comment", 200, 403, 403)
	owner.allow(space, "person", kim, "view", "comment")
	owner.restrict(page, "edit")
	check("on a page that others edit", 200, 201, 403)
}

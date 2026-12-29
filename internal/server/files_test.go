package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/occupysaas/sophidora/internal/attachments"
)

const ownFiles = "/api/sophidora/1/attachments/"

// form is a body that want sends as a form.
func form(name, content, comment string) string {
	return "--form\r\nContent-Disposition: form-data; name=\"comment\"\r\n\r\n" + comment +
		"\r\n--form\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name + "\"\r\nContent-Type: text/plain\r\n\r\n" + content + "\r\n--form--\r\n"
}

func (c *client) upload(status int, page, name, content, comment string) reply {
	c.site.t.Helper()
	return c.want(status, "POST", ownPages+page+"/attachments", form(name, content, comment))
}

// fetch returns an answer with its headers.
func (c *client) fetch(path string, header ...string) (*http.Response, string) {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.site.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(header); n += 2 {
		req.Header.Set(header[n], header[n+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(data)
}

func picture(t *testing.T, w, h int) string {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestFiles(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	page := c.addPage(c.addSpace("WORK", "Work"), "", "One")
	list := pagesPath + "/" + page + "/attachments"

	first := c.upload(201, page, `C:\\plans\\Plan ü.txt`, "one", "First")
	id := first.at("id").(string)
	equal(t, "title", first.at("title"), "Plan ü.txt")
	equal(t, "page", first.at("pageId"), page)
	equal(t, "type", first.at("mediaType"), "text/plain")
	equal(t, "comment", first.at("comment"), "First")
	equal(t, "size", first.at("fileSize"), 3.0)
	again := c.upload(201, page, "Plan ü.txt", "number two", "")
	equal(t, "the same file", again.at("id"), id)
	equal(t, "version", again.at("version", "number"), 2.0)
	c.upload(201, page, "b.txt", "", "")
	equal(t, "files", c.want(200, "GET", list, "").column("title"), "Plan ü.txt b.txt")
	equal(t, "newest change first", c.want(200, "GET", list+"?sort=-modified-date", "").column("title"), "b.txt Plan ü.txt")
	equal(t, "by name", c.want(200, "GET", list+"?filename=b.txt", "").column("title"), "b.txt")
	equal(t, "by type", c.want(200, "GET", list+"?mediaType=image/png", "").column("title"), "")
	c.want(400, "GET", list+"?sort=title", "")
	c.want(400, "GET", list+"?cursor=x", "")
	c.want(400, "GET", list+"?status=draft", "")
	equal(t, "versions", c.want(200, "GET", ownFiles+id+"/versions", "").column("fileSize"), "10 3")

	// In parts.
	for _, start := range []string{list + "?limit=1", ownFiles + id + "/versions?limit=1", list + "?limit=1&sort=-created-date"} {
		part := c.want(200, "GET", start, "")
		next := c.want(200, "GET", part.at("_links", "next").(string), "")
		if part.at("results", 0, "downloadLink") == next.at("results", 0, "downloadLink") || next.at("_links").(map[string]any)["next"] != nil {
			t.Errorf("%s: wrong second part %v", start, next.body)
		}
	}

	res, text := c.fetch(first.at("downloadLink").(string))
	equal(t, "the old version", text, "one")
	equal(t, "never opens here", res.Header.Get("Content-Disposition"), "attachment; filename*=utf-8''Plan%20%C3%BC.txt")
	equal(t, "its type", res.Header.Get("Content-Type"), "application/octet-stream")
	if policy := res.Header.Get("Content-Security-Policy"); !strings.Contains(policy, "sandbox") {
		t.Errorf("policy = %q", policy)
	}
	_, text = c.fetch(ownFiles + id + "/download")
	equal(t, "the newest version", text, "number two")
	_, text = c.fetch(ownPages + page + "/file?name=Plan+%C3%BC.txt&fresh=2")
	equal(t, "by its name", text, "number two")
	res, text = c.fetch(ownFiles+id+"/download", "Range", "bytes=7-")
	equal(t, "a part", fmt.Sprint(res.StatusCode, text), "206two")
	res, _ = c.fetch(ownFiles+id+"/download", "If-None-Match", res.Header.Get("ETag"))
	equal(t, "nothing new", res.StatusCode, 304)
	c.want(404, "GET", ownFiles+id+"/download?version=3", "")
	c.want(404, "GET", ownFiles+id+"/download?size=small", "")
	equal(t, "an old version", c.want(200, "GET", "/wiki/api/v2/attachments/"+id+"?version=1", "").at("comment"), "First")

	c.want(400, "DELETE", "/wiki/api/v2/attachments/"+id+"?purge=true", "")
	c.want(204, "DELETE", "/wiki/api/v2/attachments/"+id, "")
	c.want(400, "DELETE", "/wiki/api/v2/attachments/"+id, "")
	equal(t, "files left", c.want(200, "GET", list, "").column("title"), "b.txt")
	equal(t, "in the trash", c.want(200, "GET", list+"?status=trashed", "").column("title"), "Plan ü.txt")
	c.want(404, "GET", ownPages+page+"/file?name=Plan+%C3%BC.txt", "")
	other := c.upload(201, page, "Plan ü.txt", "three", "")
	if other.at("id") == id {
		t.Error("a file in the trash got a new version")
	}
	c.want(204, "DELETE", "/wiki/api/v2/attachments/"+id+"?purge=true", "")
	c.want(404, "GET", "/wiki/api/v2/attachments/"+id, "")
}

func TestPictures(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	page := c.addPage(c.addSpace("WORK", "Work"), "", "One")
	id := c.upload(201, page, "photo.txt", picture(t, 2000, 1000), "").at("id").(string)
	equal(t, "the content says what it is", c.want(200, "GET", "/wiki/api/v2/attachments/"+id, "").at("mediaType"), "image/png")
	for size, want := range map[string]int{"": 2000, "&size=large": 1024, "&size=small": 256} {
		for range 2 { // made, and then stored
			res, data := c.fetch(ownPages + page + "/file?name=photo.txt" + size)
			found, err := png.DecodeConfig(strings.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "width for "+size, found.Width, want)
			equal(t, "shown here", strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline"), true)
		}
	}
	// A picture that can't be read is sent as it is.
	broken := c.upload(201, page, "broken.png", "\x89PNG\r\n\x1a\n and no more", "").at("id").(string)
	for range 2 {
		res, data := c.fetch(ownFiles + broken + "/download?size=small")
		equal(t, "a broken picture", fmt.Sprint(res.StatusCode, len(data)), "200 20")
	}
	// Something that could run code isn't shown, whatever it is called.
	html := c.want(201, "POST", ownPages+page+"/attachments", strings.Replace(form("x.png", "<script>1</script>", ""), "text/plain", "image/png", 1)).at("id").(string)
	res, _ := c.fetch(ownFiles + html + "/download")
	equal(t, "a page", res.Header.Get("Content-Type"), "application/octet-stream")
}

func TestUploadsThatFail(t *testing.T) {
	t.Parallel()
	s := newSiteWith(t, &attachments.Service{Limit: 1 << 20})
	c := s.signIn("mei@example.com")
	page := c.addPage(c.addSpace("WORK", "Work"), "", "One")
	path := ownPages + page + "/attachments"
	c.upload(201, page, "full.bin", strings.Repeat("x", 1<<20), "")
	c.upload(413, page, "large.bin", strings.Repeat("x", 1<<20+1), "")
	c.upload(400, page, "", "x", "")
	c.upload(400, page, "a.txt", "x", strings.Repeat("ü", 1001))
	c.upload(201, page, "a.txt", "x", strings.Repeat("ü", 1000))
	c.want(400, "POST", path, `{}`)
	c.want(400, "POST", path, "--form--\r\n")
	c.want(400, "POST", path, strings.TrimSuffix(form("a.txt", "x", ""), "\r\n--form--\r\n"))
	c.want(400, "POST", path, strings.Replace(form("a.txt", "x", ""), `"comment"`, `"other"`, 1))
	c.want(400, "POST", path, strings.TrimSuffix(form("a.txt", "x", ""), "--form--\r\n")+form("b.txt", "x", ""))
	c.want(204, "DELETE", pagesPath+"/"+page, "")
	c.upload(400, page, "a.txt", "x", "")
	var left int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM stored_files").Scan(&left); err != nil {
		t.Fatal(err)
	}
	equal(t, "stored files", left, 2)

	off := newSiteWith(t, &attachments.Service{})
	c = off.signIn("mei@example.com")
	c.upload(403, c.addPage(c.addSpace("WORK", "Work"), "", "One"), "a.txt", "x", "")
}

// Files are on a page, so its rights and restrictions are theirs.
func TestFilesOfHiddenPages(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	owner, other := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := owner.addSpace("WORK", "Work")
	page := owner.addPage(space, "", "One")
	id := owner.upload(201, page, "a.txt", "Text", "").at("id").(string)
	file := "/wiki/api/v2/attachments/"
	check := func(why string, read, write, purge int) {
		t.Helper()
		for _, r := range [][2]string{{"GET", file + id}, {"GET", ownFiles + id + "/versions"}, {"GET", ownFiles + id + "/download"}, {"DELETE", file + id}, {"DELETE", file + id + "?purge=true"}} {
			want := read
			if r[0] == "DELETE" {
				if want = write; strings.HasSuffix(r[1], "purge=true") {
					want = purge
				}
			}
			got := other.want(want, r[0], r[1], "")
			if want == 404 {
				equal(t, r[0]+" "+why, fmt.Sprint(got.body), fmt.Sprint(other.want(404, r[0], strings.Replace(r[1], "/attachments/"+id, "/attachments/999", 1), "").body))
			}
		}
	}
	owner.restrict(page, "view")
	check("on a hidden page", 404, 404, 404)
	owner.restrict(page, "edit")
	check("on a page that others edit", 200, 403, 403)
	owner.restrict(page, "none")
	owner.allow(space, "everyone", "", "view")
	check("without the right to edit", 200, 403, 403)
	owner.allow(space, "everyone", "")
	check("in a hidden space", 404, 404, 404)
	owner.allow(space, "person", kim, "view", "edit")
	check("with the right to edit", 200, 204, 403)
}

func TestCopiedFiles(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	space := c.addSpace("WORK", "Work")
	a := c.addPage(space, "", "A")
	c.upload(201, a, "a.txt", "one", "")
	c.upload(201, a, "a.txt", "two", "Newer")
	gone := c.upload(201, a, "gone.txt", "x", "").at("id").(string)
	c.want(204, "DELETE", "/wiki/api/v2/attachments/"+gone, "")
	page := ada.want(201, "POST", ownPages+a+"/copy", `{"parentId":null,"title":"B"}`).at("id").(string)
	files := c.want(200, "GET", pagesPath+"/"+page+"/attachments", "")
	equal(t, "files", files.column("title"), "a.txt")
	equal(t, "version", files.at("results", 0, "version", "number"), 1.0)
	equal(t, "who copied it", files.at("results", 0, "version", "authorId"), s.ada)
	c.want(204, "DELETE", pagesPath+"/"+a, "")
	c.want(204, "DELETE", pagesPath+"/"+a+"?purge=true", "")
	_, text := c.fetch(ownPages + page + "/file?name=a.txt")
	equal(t, "the text after the first is gone", text, "two")
}

// Files with one name that arrive together become versions of one file.
func TestUploadsAtOnce(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.signIn("mei@example.com")
	page := c.addPage(c.addSpace("WORK", "Work"), "", "One")
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			req, _ := http.NewRequestWithContext(t.Context(), "POST", s.url+ownPages+page+"/attachments", strings.NewReader(form("a.txt", "x", "")))
			req.Header.Set("Content-Type", "multipart/form-data; boundary=form")
			res, err := c.http.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = res.Body.Close() }()
			if res.StatusCode != 201 {
				t.Errorf("upload = %d", res.StatusCode)
			}
		})
	}
	all.Wait()
	files := c.want(200, "GET", pagesPath+"/"+page+"/attachments", "")
	data, _ := json.Marshal(files.at("results"))
	equal(t, "files "+string(data), files.column("title"), "a.txt")
	equal(t, "version", files.at("results", 0, "version", "number"), 8.0)
}

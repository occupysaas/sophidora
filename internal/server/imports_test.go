package server

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/occupysaas/sophidora/internal/confluence"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

const importsPath = "/api/sophidora/1/imports"

// exported is an export of a space with one page.
func exported(t *testing.T, key string) string {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, err := z.Create("entities.xml")
	if err == nil {
		_, err = w.Write([]byte(`<hibernate-generic><object class="Space" package="x"><id name="id">1</id><property name="key"><![CDATA[` + key + `]]></property><property name="name"><![CDATA[Bicycles]]></property></object>` +
			`<object class="Page" package="x"><id name="id">10</id><property name="title"><![CDATA[Brakes]]></property><property name="space" class="Space" package="x"><id name="id">1</id></property></object></hibernate-generic>`))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func (c *client) addExport(status int, name, data string) reply {
	c.site.t.Helper()
	return c.want(status, "POST", importsPath+"/files", form(name, data, ""))
}

func TestImportsOnTheSite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db := storetest.New(t)
	runs := confluence.Service{DB: db, Folder: confluence.Folder(dir), UploadLimit: 4096}
	s := newSiteFrom(t, db, Config{Imports: runs})
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	next := func() {
		t.Helper()
		if err := runs.Next(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	last := func(path ...any) any {
		t.Helper()
		return ada.want(200, "GET", importsPath, "").at(append([]any{"run"}, path...)...)
	}

	// Only administrators.
	mei.want(403, "GET", importsPath, "")
	mei.want(403, "POST", importsPath, `{"file":"a.zip","importing":true}`)
	mei.want(403, "POST", importsPath+"/stop", "")
	mei.want(403, "DELETE", importsPath+"/files/a.zip", "")
	mei.addExport(403, "a.zip", "x")

	// Files.
	ada.addExport(201, "bikes.zip", exported(t, "BIKE"))
	equal(t, "a taken name", ada.addExport(201, "bikes.zip", "not a zip file").at("name"), "bikes (2).zip")
	equal(t, "only the last part of a path", ada.addExport(201, "../../up.zip", "x").at("name"), "up.zip")
	ada.addExport(400, "notes.txt", "x")
	ada.addExport(400, ".zip", "x")
	ada.addExport(413, "large.zip", strings.Repeat("x", 4097))
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.zip"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(dir), "secret.zip"), filepath.Join(dir, "link.zip")); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	equal(t, "nothing is left of what was refused", len(entries), 4)
	equal(t, "listed", len(ada.want(200, "GET", importsPath, "").at("files").([]any)), 3)
	for _, name := range []string{"link.zip", "..%2Fsecret.zip", "none.zip", "..%2F..%2Fetc%2Fpasswd"} {
		ada.want(404, "DELETE", importsPath+"/files/"+name, "")
	}
	ada.want(404, "POST", importsPath, `{"file":"../secret.zip","importing":false}`)
	ada.want(404, "POST", importsPath, `{"file":"link.zip","importing":false}`)
	ada.want(204, "DELETE", importsPath+"/files/up.zip", "")

	// A check changes nothing.
	equal(t, "nothing yet", ada.want(200, "GET", importsPath, "").at("run"), nil)
	ada.want(204, "POST", importsPath, `{"file":"bikes.zip","importing":false}`)
	ada.want(409, "POST", importsPath, `{"file":"bikes.zip","importing":true}`)
	ada.want(409, "DELETE", importsPath+"/files/bikes.zip", "")
	equal(t, "waits", last("state"), "waiting")
	next()
	equal(t, "checked", last("state"), "done")
	if report := last("report").(string); !strings.Contains(report, `1  pages in "Bicycles" (BIKE)`) {
		t.Error(report)
	}
	equal(t, "no space", len(ada.want(200, "GET", "/wiki/api/v2/spaces", "").at("results").([]any)), 0)

	// An import, for someone else.
	ada.want(400, "POST", importsPath, `{"file":"bikes.zip","importing":true,"ownerId":"nobody"}`)
	ada.want(400, "POST", importsPath, `{"file":"bikes.zip","importing":true,"versions":-1}`)
	ada.want(204, "POST", importsPath, `{"file":"bikes.zip","importing":true,"ownerId":"`+strings.ReplaceAll(s.mei, "-", "")+`"}`)
	next()
	equal(t, "imported", last("state"), "done")
	equal(t, "progress", last("pagesDone").(float64)+last("pages").(float64), 2.0)
	equal(t, "the owner sees it", mei.want(200, "GET", "/wiki/api/v2/spaces", "").at("results", 0, "name"), "Bicycles")

	// One that fails, one that is stopped, and one whose server is gone.
	ada.want(204, "POST", importsPath, `{"file":"bikes (2).zip","importing":true}`)
	next()
	equal(t, "failed", last("state"), "failed")
	ada.want(204, "POST", importsPath, `{"file":"bikes.zip","importing":true}`)
	ada.want(204, "POST", importsPath+"/stop", "")
	equal(t, "stopped", last("state"), "stopped")
	ada.want(204, "POST", importsPath, `{"file":"bikes.zip","importing":true}`)
	s.exec("UPDATE import_runs SET state = 'running', alive_at = now() - interval '2 minutes' WHERE state = 'waiting'")
	equal(t, "gone", last("state"), "stopped")
}

func TestImportsTurnedOff(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	equal(t, "off", ada.want(200, "GET", importsPath, "").at("enabled"), any(false))
	ada.want(403, "POST", importsPath, `{"file":"a.zip","importing":false}`)
	ada.addExport(403, "a.zip", "x")
}

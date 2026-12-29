package server

import (
	"fmt"
	"testing"
)

const importedPath = "/api/sophidora/1/imported-people"

// arrived adds someone as an import does, who wrote a version of the page and
// may see and edit it.
func (s *site) arrived(page, key, name, email string) string {
	s.t.Helper()
	var id string
	err := s.db.QueryRow(s.t.Context(), "INSERT INTO users (name, active) VALUES ($1, false) RETURNING replace(id::text, '-', '')", name).Scan(&id)
	if err != nil {
		s.t.Fatal(err)
	}
	run := func(sql string, args ...any) {
		s.t.Helper()
		if _, err := s.db.Exec(s.t.Context(), sql, args...); err != nil {
			s.t.Fatal(err)
		}
	}
	run("INSERT INTO imported_people (source_key, name, email, user_id) VALUES ($1, $2, $3, $4)", key, name, email, id)
	run("UPDATE pages SET version = version + 1, author_id = $1 WHERE id = $2", id, page)
	run(`INSERT INTO page_versions (page_id, number, title, document, author_id) SELECT id, version, title, '{"type":"doc"}', author_id FROM pages WHERE id = $1`, page)
	run("INSERT INTO space_permissions (space_id, user_id, allows) SELECT space_id, $1, '{view,edit}' FROM pages WHERE id = $2", id, page)
	run("INSERT INTO page_restrictions (page_id, user_id, can_edit) VALUES ($1, $2, true)", page, id)
	return id
}

func TestMatchImportedPeople(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kim := s.addUser("kim@example.com", "Kim Lind", false)
	ada, mei, other := s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("kim@example.com")
	space := ada.addSpace("WORK", "Workshop")
	page := ada.addPage(space, "", "Plan")
	ada.allow(space, "everyone", "")
	ada.restrict(page, "view")
	// Kim can delete already, and is in the list of the page without editing.
	ada.allow(space, "person", kim, "view", "delete")
	ada.restrict(page, "view", kim)
	first := s.arrived(page, "u1", "K. Lind", "")
	s.arrived(page, "u2", "Mei T", "MEI@example.com")
	s.arrived(page, "u3", "Lee", "lee@example.com")
	s.arrived(page, "", "Unknown person", "")

	list := ada.want(200, "GET", importedPath, "")
	equal(t, "waiting", list.column("name"), "K. Lind Lee Mei T")
	equal(t, "wrote", list.at("results", 0, "versions"), 1.0)
	equal(t, "same address", list.at("results", 2, "sameEmail", "name"), "Mei Tanaka")
	equal(t, "no account with it", list.at("results", 1, "sameEmail"), nil)
	equal(t, "search", ada.want(200, "GET", importedPath+"?query=LEE@", "").column("name"), "Lee")
	part := ada.want(200, "GET", importedPath+"?limit=2", "")
	equal(t, "parts", part.column("name")+" "+ada.want(200, "GET", part.at("_links", "next").(string), "").column("name"), "K. Lind Lee Mei T")

	mei.want(404, "GET", pagesPath+"/"+page, "")
	for _, r := range [][3]string{{"GET", importedPath, ""}, {"PUT", importedPath + "/" + first, `{"accountId":"` + s.mei + `"}`}, {"POST", importedPath + "/match", ""}} {
		mei.want(403, r[0], r[1], r[2])
	}
	ada.want(404, "PUT", importedPath+"/"+s.mei, `{"accountId":"`+kim+`"}`)
	ada.want(400, "PUT", importedPath+"/"+first, `{"accountId":"`+first+`"}`)
	ada.want(400, "PUT", importedPath+"/"+first, `{"accountId":"x"}`)

	ada.want(204, "PUT", importedPath+"/"+first, `{"accountId":"`+kim+`"}`)
	equal(t, "both rights", fmt.Sprint(other.want(200, "GET", ownSpaces+space+"/rights", "").at("rights")), "[view edit delete]")
	equal(t, "both in the list", other.want(200, "GET", ownPages+page+"/document", "").at("canEdit"), true)
	equal(t, "wrote it", other.want(200, "GET", pagesPath+"/"+page+"/versions/2", "").at("authorId"), kim)
	ada.want(404, "PUT", importedPath+"/"+first, `{"accountId":"`+kim+`"}`)

	equal(t, "matched", ada.want(200, "POST", importedPath+"/match", "").at("matched"), 1.0)
	mei.want(200, "GET", pagesPath+"/"+page, "")
	equal(t, "the rest", ada.want(200, "GET", importedPath, "").column("name"), "Lee")
	equal(t, "nothing left to match", ada.want(200, "POST", importedPath+"/match", "").at("matched"), 0.0)
}

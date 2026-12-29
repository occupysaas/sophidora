package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

// historyRoutes adds the operations on versions and drafts.
func (s *Service) historyRoutes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/versions", accounts.Require(s.versions))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/versions/{number}", accounts.Require(s.getVersion))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/versions/{number}/document", accounts.Require(s.versionDocument))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/versions/{number}/restore", accounts.Require(s.restore))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/draft", accounts.Require(s.getDraft))
	mux.HandleFunc("PUT "+auth.Path+"/pages/{id}/draft", accounts.Require(s.saveDraft))
	mux.HandleFunc("DELETE "+auth.Path+"/pages/{id}/draft", accounts.Require(s.deleteDraft))
}

var (
	errVersion = httpapi.Fail(http.StatusNotFound, "The page has no such version.")
	errDraft   = httpapi.Fail(http.StatusNotFound, "You have no draft of this page.")
)

// versionNumber reads the version in the path.
func versionNumber(r *http.Request) (int, error) {
	n, err := strconv.ParseInt(r.PathValue("number"), 10, 32)
	if err != nil || n < 1 {
		return 0, httpapi.Invalid(map[string]string{"number": "It must be a whole number from 1."})
	}
	return int(n), nil
}

func (s *Service) versions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	sort := q.OneOf("sort", "modified-date", "-modified-date")
	if sort == "" {
		sort = "-modified-date"
	}
	body, limit, after := q.OneOf("body-format", "storage") != "", q.Int("limit", 25, 1, 250), q.Cursor(sort)
	if err := q.Err(); err != nil {
		return err
	}
	if _, err := find(r.Context(), s.DB, u.ID, id, false, ""); err != nil {
		return err
	}
	// Numbers go up with time. An import can have two versions of one moment.
	compare, way := ">", "ASC"
	if sort == "-modified-date" {
		compare, way = "<", "DESC"
	}
	start := int64(0)
	if after != nil {
		start = after.ID
	}
	document := "NULL::text"
	if body {
		document = "document::text"
	}
	rows, err := s.DB.Query(r.Context(), `SELECT number, replace(author_id::text, '-', ''), created_at, message, minor, title, `+document+` FROM page_versions
		WHERE page_id = $1 AND (NOT $2 OR number `+compare+` $3) ORDER BY number `+way+` LIMIT $4`, id, after != nil, start, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	base := s.Origin(r)
	answer := api.PageVersions{Results: []api.PageVersion{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	var documents [][]byte
	size := 0
	for rows.Next() {
		var v api.PageVersion
		var doc []byte
		if err := rows.Scan(&v.Number, &v.AuthorId, &v.CreatedAt, &v.Message, &v.MinorEdit, &v.Page.Title, &doc); err != nil {
			return err
		}
		size += len(doc)
		if n := len(answer.Results); n == limit || n > 0 && size > maxInAnswer {
			next := q.Next(w, r, httpapi.Cursor{Sort: sort, ID: int64(answer.Results[n-1].Number)})
			answer.UnderscoreLinks.Next = &next
			break
		}
		v.Page.Id = text(id)
		answer.Results, documents = append(answer.Results, v), append(documents, doc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i, doc := range documents {
		if doc == nil {
			continue
		}
		if answer.Results[i].Page.Body.Storage, err = InStorage(r.Context(), s.DB, u.ID, id, doc); err != nil {
			return err
		}
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// InStorage is a stored document of a page in storage format, as person reads it.
func InStorage(ctx context.Context, db *pgxpool.Pool, person string, page int64, document []byte) (*api.BodyValue, error) {
	document, err := links.Fill(ctx, db, person, page, document)
	if err != nil {
		return nil, err
	}
	var doc storageformat.Node
	if err := json.Unmarshal(document, &doc); err != nil {
		return nil, err
	}
	return &api.BodyValue{Representation: "storage", Value: storageformat.ToStorage(&doc)}, nil
}

func (s *Service) getVersion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	number, err := versionNumber(r)
	if err != nil {
		return err
	}
	p, err := findVersion(r.Context(), s.DB, u.ID, id, number, false)
	if err != nil {
		return err
	}
	v := p.version
	answer := api.VersionDetails{Number: v.Number, AuthorId: v.AuthorId, CreatedAt: v.CreatedAt, Message: v.Message}
	// An imported page can lack some numbers.
	err = s.DB.QueryRow(r.Context(), `SELECT max(number) FILTER (WHERE number < $2), min(number) FILTER (WHERE number > $2)
		FROM page_versions WHERE page_id = $1`, id, number).Scan(&answer.PrevVersion, &answer.NextVersion)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) versionDocument(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	number, err := versionNumber(r)
	if err != nil {
		return err
	}
	p, err := findVersion(r.Context(), s.DB, u.ID, id, number, true)
	if err != nil {
		return err
	}
	return s.answerDocument(w, r, u, p, nil)
}

// restore publishes an old version again, so the versions since then stay.
func (s *Service) restore(w http.ResponseWriter, r *http.Request, u auth.User) error {
	number, err := versionNumber(r)
	if err != nil {
		return err
	}
	p, err := s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		var there bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM page_versions WHERE page_id = $1 AND number = $2)", p.id, number).Scan(&there); err != nil {
			return err
		}
		if !there {
			return errVersion
		}
		if number == p.latest {
			return nil
		}
		// Another page can have the old title by now. The text matters more.
		var title string
		err := tx.QueryRow(r.Context(), `SELECT CASE WHEN EXISTS (SELECT FROM pages WHERE space_id = $3 AND title = v.title AND status = 'current' AND id <> $1)
			THEN $4 ELSE v.title END FROM page_versions v WHERE v.page_id = $1 AND v.number = $2`, p.id, number, p.space, p.title).Scan(&title)
		if err != nil {
			return err
		}
		return publishFrom(r.Context(), tx, p, number, title, nil, fmt.Sprintf("Restored version %d", number), false, u.ID)
	})
	if err != nil {
		return err
	}
	return s.answerNewest(w, r, u, p.id)
}

type draft struct {
	BasedOn  int             `json:"basedOn"`
	Title    string          `json:"title"`
	Document json.RawMessage `json:"document"`
	SavedAt  time.Time       `json:"savedAt"`
}

const draftColumns = "based_on, title, document::text, saved_at"

func (s *Service) answerDraft(w http.ResponseWriter, r *http.Request, u auth.User, page int64, row pgx.Row, missing error) error {
	var d draft
	var document []byte
	err := row.Scan(&d.BasedOn, &d.Title, &document, &d.SavedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	if d.Document, err = WithContent(r.Context(), s.DB, u.ID, page, document); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, d)
	return nil
}

func (s *Service) getDraft(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	if _, err := find(r.Context(), s.DB, u.ID, id, false, ""); err != nil {
		return err
	}
	return s.answerDraft(w, r, u, id, s.DB.QueryRow(r.Context(), "SELECT "+draftColumns+" FROM page_drafts WHERE page_id = $1 AND user_id = $2", id, u.ID), errDraft)
}

// saveDraft also takes a draft of an old version: that someone else published
// meanwhile is no reason to lose it. Publishing it then says so.
func (s *Service) saveDraft(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, err := httpapi.ReadUpTo[struct {
		BasedOn  int
		Title    string
		Document *storageformat.Node
	}](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if utf8.RuneCountInString(body.Title) > 255 {
		problems["title"] = "It can have at most 255 characters."
	}
	CheckDocument(body.Document, problems)
	p, err := find(r.Context(), s.DB, u.ID, id, false, "")
	if err != nil {
		return err
	}
	if _, err := access.Require(r.Context(), s.DB, u.ID, p.space, access.Edit, errMissing); err != nil {
		return err
	}
	if may, err := mayEdit(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	} else if !may {
		return errRestricted
	}
	if body.BasedOn < 1 || body.BasedOn > p.latest {
		problems["basedOn"] = "The page has no such version."
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	document, err := json.Marshal(body.Document)
	if err != nil {
		return err
	}
	return s.answerDraft(w, r, u, id, s.DB.QueryRow(r.Context(), `INSERT INTO page_drafts (page_id, user_id, based_on, title, document)
		SELECT id, $2, $3, $4, $5::text::jsonb FROM pages WHERE id = $1 AND status = 'current'
		ON CONFLICT (page_id, user_id) DO UPDATE SET based_on = excluded.based_on, title = excluded.title, document = excluded.document, saved_at = now()
		RETURNING `+draftColumns, id, u.ID, body.BasedOn, body.Title, string(document)), errNotInUse)
}

func (s *Service) deleteDraft(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	if _, err := find(r.Context(), s.DB, u.ID, id, false, ""); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), "DELETE FROM page_drafts WHERE page_id = $1 AND user_id = $2", id, u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

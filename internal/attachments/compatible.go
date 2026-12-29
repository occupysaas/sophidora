package attachments

import (
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

func (s *Service) everywhere(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.search(w, r, u, nil)
}

func (s *Service) compatibleVersions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	sort := q.OneOf("sort", "modified-date", "-modified-date")
	if sort == "" {
		sort = "-modified-date"
	}
	limit, after := q.Int("limit", 25, 1, 250), q.Cursor(sort)
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.find(r, u, 0)
	if err != nil {
		return err
	}
	// Numbers go up with time.
	compare, way := ">", "ASC"
	if sort == "-modified-date" {
		compare, way = "<", "DESC"
	}
	start := int64(0)
	if after != nil {
		start = after.ID
	}
	found, links, err := s.part(w, r, q, limit, func(a attachment) httpapi.Cursor { return httpapi.Cursor{Sort: sort, ID: int64(a.version.Number)} },
		columns+from+" AND a.id = $2 AND (NOT $3 OR v.number::bigint "+compare+" $4) ORDER BY v.number "+way+" LIMIT $5", u.ID, a.id, after != nil, start, limit+1)
	if err != nil {
		return err
	}
	answer := api.AttachmentVersions{Results: []api.AttachmentVersion{}, UnderscoreLinks: links}
	for _, a := range found {
		v := api.AttachmentVersion{Number: a.version.Number, CreatedAt: a.version.CreatedAt, AuthorId: a.version.AuthorId, Message: a.version.Message}
		v.Attachment.Id, v.Attachment.Title = text(a.id), a.title
		answer.Results = append(answer.Results, v)
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) compatibleVersion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	number, err := strconv.ParseInt(r.PathValue("number"), 10, 32)
	if err != nil || number < 1 {
		return httpapi.Invalid(map[string]string{"number": "It must be a whole number from 1."})
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	newest, err := s.find(r, u, 0)
	if err != nil {
		return err
	}
	a, err := s.byID(r, u, newest.id, int(number))
	if err != nil {
		return err
	}
	v := a.version
	answer := api.VersionDetails{Number: v.Number, CreatedAt: v.CreatedAt, AuthorId: v.AuthorId, Message: v.Message}
	if v.Number > 1 {
		before := v.Number - 1
		answer.PrevVersion = &before
	}
	if v.Number < newest.version.Number {
		next := v.Number + 1
		answer.NextVersion = &next
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// rest is a file as version 1 of Confluence's API has it. Only that one adds files.
func (a attachment) rest() api.RestContent {
	shown := a.show()
	message := a.version.Message
	return api.RestContent{
		Id: shown.Id, Type: "attachment", Status: a.status, Title: a.title,
		Version:         &api.RestVersion{Number: a.version.Number, When: a.version.CreatedAt, Message: &message},
		Extensions:      &api.RestFile{MediaType: a.kind, FileSize: a.size, Comment: message},
		UnderscoreLinks: api.RestLinks{Webui: &shown.WebuiLink, Download: &shown.DownloadLink},
	}
}

func (s *Service) sendOne(w http.ResponseWriter, r *http.Request, a attachment) {
	base := s.Origin(r)
	httpapi.JSON(w, http.StatusOK, api.RestContents{Results: []api.RestContent{a.rest()}, Limit: 1, Size: 1, UnderscoreLinks: api.RestLinks{Base: &base}})
}

func (s *Service) restUpload(fresh bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		q := httpapi.ReadQuery(r)
		q.OneOf("status", "current")
		if err := q.Err(); err != nil {
			return err
		}
		a, err := s.add(r, u, how{compatible: true, fresh: fresh})
		if err != nil {
			return err
		}
		s.sendOne(w, r, a)
		return nil
	}
}

func (s *Service) restUpdate(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := PathID(r, "attachment")
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	a, err := s.add(r, u, how{compatible: true, file: id})
	if err != nil {
		return err
	}
	s.sendOne(w, r, a)
	return nil
}

// restDescribe changes what is known about a file. Its name stays, because pages
// name their files. A picture is what its contents say.
func (s *Service) restDescribe(w http.ResponseWriter, r *http.Request, u auth.User) error {
	page, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	id, err := PathID(r, "attachment")
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	body, err := httpapi.Read[api.RestFileUpdate](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if strings.TrimPrefix(body.Id, "att") != text(id) {
		problems["id"] = "It must be the file in the address."
	}
	if body.Type != "attachment" {
		problems["type"] = "It must be attachment."
	}
	if body.Status != nil && *body.Status != "current" {
		problems["status"] = "It must be current."
	}
	if body.Container != nil {
		problems["container"] = "A file can't move to another page here."
	}
	var kind, comment *string
	if body.Metadata != nil {
		kind, comment = body.Metadata.MediaType, body.Metadata.Comment
	}
	if comment != nil && (strings.ContainsRune(*comment, 0) || utf8.RuneCountInString(*comment) > maxComment) {
		problems["metadata"] = "The comment can have at most 1000 characters."
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	var a attachment
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := pages.MayChange(r.Context(), tx, u.ID, page, access.Edit); err != nil {
			return err
		}
		read := func() (err error) {
			a, err = one(tx.QueryRow(r.Context(), columns+from+" AND a.id = $2 AND a.page_id = $3 AND a.status = 'current' AND v.number = a.version", u.ID, id, page))
			return err
		}
		if err := read(); err != nil {
			return err
		}
		if body.Title != nil && *body.Title != a.title {
			return httpapi.Invalid(map[string]string{"title": "A file can't get another name here. Add it with the new name."})
		}
		// This makes no version, so both numbers mean the newest one.
		if n := body.Version.Number; n != a.version.Number && n != a.version.Number+1 {
			return httpapi.Fail(http.StatusConflict, "Someone else sent a newer version of this file.")
		}
		if kind != nil && !slices.Contains(images, a.kind) {
			known, _, err := mime.ParseMediaType(*kind)
			if err != nil || !strings.Contains(known, "/") || len(known) > 100 || !utf8.ValidString(known) || slices.Contains(images, known) {
				return httpapi.Invalid(map[string]string{"metadata": "The file can't have this type."})
			}
			if _, err := tx.Exec(r.Context(), "UPDATE stored_files SET media_type = $2 WHERE id = $1", a.file, known); err != nil {
				return err
			}
		}
		if comment != nil {
			if _, err := tx.Exec(r.Context(), "UPDATE attachment_versions SET comment = $3 WHERE attachment_id = $1 AND number = $2", id, a.version.Number, *comment); err != nil {
				return err
			}
		}
		return read()
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, a.rest())
	return nil
}

func (s *Service) restDownload(w http.ResponseWriter, r *http.Request, u auth.User) error {
	page, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	id, err := PathID(r, "attachment")
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	number := q.Int("version", 0, 1, 1<<31-1)
	q.OneOf("status", "current")
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.byID(r, u, id, number)
	if err != nil {
		return err
	}
	if a.page != page || a.status != "current" {
		return errMissing
	}
	http.Redirect(w, r, a.show().DownloadLink, http.StatusFound)
	return nil
}

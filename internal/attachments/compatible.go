package attachments

import (
	"net/http"
	"strconv"

	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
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
func (s *Service) rest(w http.ResponseWriter, r *http.Request, a attachment) {
	base, shown := s.Origin(r), a.show()
	message := a.version.Message
	content := api.RestContent{
		Id: shown.Id, Type: "attachment", Status: a.status, Title: a.title,
		Version:         &api.RestVersion{Number: a.version.Number, When: a.version.CreatedAt, Message: &message},
		Extensions:      &api.RestFile{MediaType: a.kind, FileSize: a.size, Comment: message},
		UnderscoreLinks: api.RestLinks{Webui: &shown.WebuiLink, Download: &shown.DownloadLink},
	}
	httpapi.JSON(w, http.StatusOK, api.RestContents{Results: []api.RestContent{content}, Limit: 1, Size: 1, UnderscoreLinks: api.RestLinks{Base: &base}})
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
		s.rest(w, r, a)
		return nil
	}
}

func (s *Service) restUpdate(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := pathID(r, "attachment")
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
	s.rest(w, r, a)
	return nil
}

func (s *Service) restDownload(w http.ResponseWriter, r *http.Request, u auth.User) error {
	page, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "attachment")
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

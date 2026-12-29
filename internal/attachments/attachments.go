// Package attachments stores the files on pages and answers their operations.
package attachments

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
	"github.com/occupysaas/sophidora/internal/s3"
)

const (
	maxComment = 1000
	// previewTime is how long making a preview may take.
	previewTime = 20 * time.Second
)

// Service answers the operations on files.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
	// Limit is the largest file in bytes. With 0 nobody can add files.
	Limit int64
	// Bucket is where files move to. Without one they stay in the database.
	Bucket *s3.Client
	// KeepDays is how long a file stays after nothing uses it. With 0 it is 7.
	KeepDays int
	// making has a place for each preview that is made at the same time.
	making chan struct{}
}

// Routes adds the operations. Whoever can see a page can see its files.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	s.making = make(chan struct{}, 2)
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/attachments", accounts.Require(s.list))
	mux.HandleFunc("GET /wiki/api/v2/attachments/{id}", accounts.Require(s.get))
	mux.HandleFunc("DELETE /wiki/api/v2/attachments/{id}", accounts.Require(s.delete))
	mux.HandleFunc("GET /wiki/api/v2/attachments", accounts.Require(s.everywhere))
	mux.HandleFunc("GET /wiki/api/v2/attachments/{id}/versions", accounts.Require(s.compatibleVersions))
	mux.HandleFunc("GET /wiki/api/v2/attachments/{id}/versions/{number}", accounts.Require(s.compatibleVersion))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/child/attachment", accounts.Require(s.restList))
	mux.HandleFunc("PUT /wiki/rest/api/content/{id}/child/attachment", accounts.Require(s.restUpload(false)))
	mux.HandleFunc("POST /wiki/rest/api/content/{id}/child/attachment", accounts.Require(s.restUpload(true)))
	mux.HandleFunc("POST /wiki/rest/api/content/{id}/child/attachment/{attachment}/data", accounts.Require(s.restUpdate))
	mux.HandleFunc("PUT /wiki/rest/api/content/{id}/child/attachment/{attachment}", accounts.Require(s.restDescribe))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/child/attachment/{attachment}/download", accounts.Require(s.restDownload))
	mux.HandleFunc("GET "+auth.Path+"/attachments/{id}/versions", accounts.Require(s.versions))
	mux.HandleFunc("GET "+auth.Path+"/attachments/{id}/download", accounts.Require(s.download))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/attachments", accounts.Require(s.upload))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/file", accounts.Require(s.byName))
}

var (
	errMissing   = httpapi.Fail(http.StatusNotFound, "The file was not found.")
	errNoPreview = errors.New("no preview can be made")
)

// attachment is a row of attachments with one of its versions.
type attachment struct {
	id, page          int64
	title, status     string
	created, modified time.Time
	version           api.Version
	file, size        int64
	kind              string
}

const (
	columns = `SELECT a.id, a.page_id, a.title, a.status, a.created_at, a.modified_at,
		v.number, replace(v.author_id::text, '-', ''), v.created_at, v.comment, f.id, f.size, f.media_type`
	// from needs a condition on v.number.
	from = ` FROM attachments a JOIN pages p ON p.id = a.page_id JOIN attachment_versions v ON v.attachment_id = a.id
		JOIN stored_files f ON f.id = v.file_id WHERE` + access.VisiblePage
)

func scan(row pgx.Row) (a attachment, err error) {
	err = row.Scan(&a.id, &a.page, &a.title, &a.status, &a.created, &a.modified,
		&a.version.Number, &a.version.AuthorId, &a.version.CreatedAt, &a.version.Message, &a.file, &a.size, &a.kind)
	return a, err
}

func one(row pgx.Row) (attachment, error) {
	a, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errMissing
	}
	return a, err
}

// find reads the file in the path with a version, or its newest one for 0.
func (s *Service) find(r *http.Request, u auth.User, number int) (attachment, error) {
	id, err := PathID(r, "id")
	if err != nil {
		return attachment{}, err
	}
	return s.byID(r, u, id, number)
}

// PathID reads the id of a file. Programs for Confluence can write att before it.
func PathID(r *http.Request, name string) (int64, error) {
	id, ok := httpapi.ParseID(strings.TrimPrefix(r.PathValue(name), "att"))
	if !ok {
		return 0, httpapi.Invalid(map[string]string{name: "It must be a number."})
	}
	return id, nil
}

// PageOf returns the page of a file that the person can see.
func PageOf(ctx context.Context, db querier, person string, id int64) (page int64, err error) {
	err = db.QueryRow(ctx, "SELECT p.id FROM attachments a JOIN pages p ON p.id = a.page_id WHERE a.id = $2 AND"+access.VisiblePage, person, id).Scan(&page)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errMissing
	}
	return page, err
}

func (s *Service) byID(r *http.Request, u auth.User, id int64, number int) (attachment, error) {
	return one(s.DB.QueryRow(r.Context(), columns+from+" AND a.id = $2 AND v.number = CASE WHEN $3 = 0 THEN a.version ELSE $3 END", u.ID, id, number))
}

func text(id int64) string { return strconv.FormatInt(id, 10) }

func (a attachment) show() api.Attachment {
	page := "/pages/" + text(a.page)
	return api.Attachment{
		Id: text(a.id), Status: api.AttachmentStatus(a.status), Title: a.title, CreatedAt: a.created, PageId: text(a.page), MediaType: a.kind, MediaTypeDescription: a.kind, FileId: text(a.file),
		Comment: a.version.Message, FileSize: a.size, WebuiLink: page, DownloadLink: fmt.Sprintf("%s/attachments/%d/download?version=%d", auth.Path, a.id, a.version.Number), Version: a.version,
	}
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	number := q.Int("version", 0, 1, 1<<31-1)
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.find(r, u, number)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, a.show())
	return nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	return s.search(w, r, u, &id)
}

// search lists the files of a page, or of all pages that aren't in the trash.
func (s *Service) search(w http.ResponseWriter, r *http.Request, u auth.User, page *int64) error {
	q := httpapi.ReadQuery(r)
	statuses := q.Several("status", "current", "trashed")
	if statuses == nil {
		statuses = []string{"current"}
	}
	filter := func(name string) *string {
		if !q.Has(name) {
			return nil
		}
		t := q.Text(name)
		return &t
	}
	kind, name := filter("mediaType"), filter("filename")
	sort := q.OneOf("sort", "created-date", "-created-date", "modified-date", "-modified-date")
	if sort == "" {
		sort = "created-date"
	}
	limit, after := q.Int("limit", 50, 1, 250), q.Cursor(sort)
	start := httpapi.Cursor{Value: time.Time{}.Format(time.RFC3339Nano)}
	if after != nil {
		start = *after
		if _, err := time.Parse(time.RFC3339Nano, after.Value); err != nil {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	if page != nil {
		if err := pages.CanSee(r.Context(), s.DB, u.ID, *page); err != nil {
			return err
		}
	}
	by, down := strings.CutPrefix(sort, "-")
	column, compare, way := "a.created_at", ">", "ASC"
	if by == "modified-date" {
		column = "a.modified_at"
	}
	if down {
		compare, way = "<", "DESC"
	}
	return s.listed(w, r, q, limit, func(a attachment) httpapi.Cursor {
		value := a.created
		if by == "modified-date" {
			value = a.modified
		}
		return httpapi.Cursor{Sort: sort, Value: value.Format(time.RFC3339Nano), ID: a.id}
	}, columns+from+` AND (a.page_id = $2 OR $2::bigint IS NULL AND p.status <> 'trashed') AND v.number = a.version AND a.status = ANY($3) AND ($4::text IS NULL OR f.media_type = $4) AND ($5::text IS NULL OR a.title = $5)
		AND (NOT $6 OR (`+column+`, a.id) `+compare+` ($7::timestamptz, $8::bigint)) ORDER BY `+column+" "+way+", a.id "+way+" LIMIT $9",
		u.ID, page, statuses, kind, name, after != nil, start.Value, start.ID, limit+1)
}

func (s *Service) versions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 50, 1, 250), q.Cursor("number")
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.find(r, u, 0)
	if err != nil {
		return err
	}
	start := int64(1 << 31)
	if after != nil {
		start = after.ID
	}
	return s.listed(w, r, q, limit, func(a attachment) httpapi.Cursor { return httpapi.Cursor{Sort: "number", ID: int64(a.version.Number)} },
		columns+from+" AND a.id = $2 AND v.number < $3::bigint ORDER BY v.number DESC LIMIT $4", u.ID, a.id, start, limit+1)
}

// part reads a part of a list. The query must ask for one more than the limit.
func (s *Service) part(w http.ResponseWriter, r *http.Request, q *httpapi.Query, limit int, cursor func(attachment) httpapi.Cursor, sql string, args ...any) ([]attachment, api.ListLinks, error) {
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	rows, err := s.DB.Query(r.Context(), sql, args...)
	if err != nil {
		return nil, links, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (attachment, error) { return scan(row) })
	if err != nil {
		return nil, links, err
	}
	if len(found) > limit {
		found = found[:limit]
		next := q.Next(w, r, cursor(found[limit-1]))
		links.Next = &next
	}
	return found, links, nil
}

func (s *Service) listed(w http.ResponseWriter, r *http.Request, q *httpapi.Query, limit int, cursor func(attachment) httpapi.Cursor, sql string, args ...any) error {
	found, links, err := s.part(w, r, q, limit, cursor, sql, args...)
	if err != nil {
		return err
	}
	answer := api.Attachments{Results: []api.Attachment{}, UnderscoreLinks: links}
	for _, a := range found {
		answer.Results = append(answer.Results, a.show())
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) download(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	number, size := q.Int("version", 0, 1, 1<<31-1), q.OneOf("size", "small", "large")
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.find(r, u, number)
	if err != nil {
		return err
	}
	return s.send(w, r, a, size)
}

// byName sends a file that the text of a page names.
func (s *Service) byName(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	name, size := q.Text("name"), q.OneOf("size", "small", "large")
	_ = q.Text("fresh") // only makes the address another one
	if err := q.Err(); err != nil {
		return err
	}
	a, err := one(s.DB.QueryRow(r.Context(), columns+from+" AND a.page_id = $2 AND a.title = $3 AND a.status = 'current' AND v.number = a.version", u.ID, id, name))
	if err != nil {
		return err
	}
	return s.send(w, r, a, size)
}

// send answers with the file or, for a size, with a smaller copy of a picture.
func (s *Service) send(w http.ResponseWriter, r *http.Request, a attachment, size string) error {
	picture := slices.Contains(images, a.kind)
	if size != "" {
		if !picture {
			return httpapi.Fail(http.StatusNotFound, "This file is no picture that can be shown.")
		}
		// A copy of a GIF wouldn't move. Nothing here reads WebP.
		if a.kind != "image/webp" && (a.kind != "image/gif" || size == "small") {
			kind, data, err := s.preview(r.Context(), a, size == "large")
			if err == nil {
				careful(w.Header(), kind, text(a.file)+"-"+size)
				w.Header().Set("Content-Disposition", "inline")
				http.ServeContent(w, r, "", a.version.CreatedAt, bytes.NewReader(data))
				return nil
			}
			if !errors.Is(err, errNoPreview) {
				return err
			}
		}
	}
	kind, place := "application/octet-stream", "attachment"
	if picture {
		kind, place = a.kind, "inline"
	}
	careful(w.Header(), kind, text(a.file))
	// Large files may take longer than other answers, but not for ever.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5*time.Minute + time.Duration(a.size>>10)*time.Second))
	w.Header().Set("Content-Disposition", mime.FormatMediaType(place, map[string]string{"filename": a.title}))
	http.ServeContent(w, r, "", a.version.CreatedAt, s.open(r.Context(), a.file, a.size))
	return nil
}

// careful sets the headers for something that people uploaded.
func careful(h http.Header, kind, version string) {
	h.Set("Content-Type", kind)
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	// The content never changes, but the right to see it can.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+version+`"`)
}

// preview returns the stored copy of a picture, and makes it if there is none.
func (s *Service) preview(ctx context.Context, a attachment, large bool) (kind string, data []byte, err error) {
	kind, data, err = s.stored(ctx, a.file, large)
	if !errors.Is(err, pgx.ErrNoRows) {
		return kind, data, err
	}
	select {
	case s.making <- struct{}{}:
		defer func() { <-s.making }()
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
	// Someone else may have made it while this request was waiting.
	kind, data, err = s.stored(ctx, a.file, large)
	if !errors.Is(err, pgx.ErrNoRows) {
		return kind, data, err
	}
	// Goes on if the reader leaves, so that no picture is started again and again.
	ctx = context.WithoutCancel(ctx)
	limited, cancel := context.WithTimeout(ctx, previewTime)
	defer cancel()
	kind, small, big, err := makePreview(limited, s.open(limited, a.file, a.size))
	if err != nil && !errors.Is(err, errNoPreview) {
		return "", nil, err
	}
	_, failed := s.DB.Exec(ctx, "INSERT INTO stored_previews (file_id, media_type, small, large) SELECT id, nullif($2, ''), $3, $4 FROM stored_files WHERE id = $1 ON CONFLICT DO NOTHING", a.file, kind, small, big)
	if large {
		small = big
	}
	return kind, small, errors.Join(err, failed)
}

func (s *Service) stored(ctx context.Context, file int64, large bool) (kind string, data []byte, err error) {
	err = s.DB.QueryRow(ctx, "SELECT coalesce(media_type, ''), CASE WHEN $2 THEN large ELSE small END FROM stored_previews WHERE file_id = $1", file, large).Scan(&kind, &data)
	if err == nil && kind == "" {
		err = errNoPreview
	}
	return kind, data, err
}

func (s *Service) upload(w http.ResponseWriter, r *http.Request, u auth.User) error {
	a, err := s.add(r, u, how{})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, a.show())
	return nil
}

// how says what a file that arrives may do.
type how struct {
	// compatible forms have a field more.
	compatible bool
	// fresh refuses a name that the page has already.
	fresh bool
	// file is the one that gets a new version, whatever the name of what is sent.
	file int64
}

// add puts the file in the form on the page in the path. Nobody sees it before
// it is complete.
func (s *Service) add(r *http.Request, u auth.User, how how) (a attachment, err error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return a, err
	}
	// Refuse people without the right before their file arrives.
	if _, err := pages.MayChange(r.Context(), s.DB, u.ID, id, access.Edit); err != nil {
		return a, err
	}
	if s.Limit <= 0 {
		return a, httpapi.Fail(http.StatusForbidden, "Adding files is turned off on this server.")
	}
	var up received
	defer func() {
		if up.file != 0 && !up.used {
			_ = Discard(r.Context(), s.DB, up.file)
		}
	}()
	if err := s.receive(r, &up, how.compatible); err != nil {
		return a, err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		// The person may have lost the right since then. This also locks the page,
		// so that two files with one name become two versions.
		if _, err := pages.MayChange(r.Context(), tx, u.ID, id, access.Edit); err != nil {
			return err
		}
		if how.file != 0 {
			err := tx.QueryRow(r.Context(), "SELECT title FROM attachments WHERE id = $1 AND page_id = $2 AND status = 'current'", how.file, id).Scan(&up.name)
			if errors.Is(err, pgx.ErrNoRows) {
				return errMissing
			}
			if err != nil {
				return err
			}
		}
		if how.fresh {
			var taken bool
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM attachments WHERE page_id = $1 AND title = $2 AND status = 'current')", id, up.name).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return httpapi.Invalid(map[string]string{"file": "The page has a file with this name."})
			}
		}
		added, err := Add(r.Context(), tx, id, up.name, up.file, u.ID, up.comment)
		if err != nil {
			return err
		}
		a, err = one(tx.QueryRow(r.Context(), columns+from+" AND a.id = $2 AND v.number = a.version", u.ID, added))
		return err
	})
	up.used = err == nil
	return a, err
}

// Add gives a page a stored file. If it has one with this name, that gets a new version.
func Add(ctx context.Context, tx pgx.Tx, page int64, name string, file int64, person, comment string) (id int64, err error) {
	number := 1
	err = tx.QueryRow(ctx, "UPDATE attachments SET version = version + 1, modified_at = now() WHERE page_id = $1 AND title = $2 AND status = 'current' RETURNING id, version", page, name).Scan(&id, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, "INSERT INTO attachments (page_id, title) VALUES ($1, $2) RETURNING id", page, name).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO attachment_versions (attachment_id, number, file_id, author_id, comment) VALUES ($1, $2, $3, $4, $5)", id, number, file, person, comment); err != nil {
		return 0, err
	}
	return id, Use(ctx, tx, file)
}

type received struct {
	file          int64
	name, comment string
	used          bool
}

func (s *Service) receive(r *http.Request, up *received, compatible bool) error {
	form, err := r.MultipartReader()
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "Send the file as multipart/form-data.")
	}
	broken := httpapi.Fail(http.StatusBadRequest, "The form with the file is not complete.")
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return broken
		}
		switch part.FormName() {
		case "file":
			if up.file != 0 || part.FileName() == "" {
				return httpapi.Invalid(map[string]string{"file": "Send one file, with its name."})
			}
			up.name = CleanName(part.FileName())
			up.file, err = Save(r.Context(), s.DB, part, part.Header.Get("Content-Type"), s.Limit)
			switch {
			case errors.Is(err, ErrTooLarge):
				return httpapi.Fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("%q is larger than %d MiB.", up.name, s.Limit>>20))
			case errors.Is(err, ErrBroken):
				return broken
			case err != nil:
				return err
			}
		case "comment":
			data, err := io.ReadAll(io.LimitReader(part, 4*maxComment+1))
			if err != nil {
				return broken
			}
			if up.comment = string(data); !utf8.Valid(data) || strings.ContainsRune(up.comment, 0) || utf8.RuneCount(data) > maxComment {
				return httpapi.Invalid(map[string]string{"comment": "It can have at most 1000 characters."})
			}
		case "minorEdit":
			// It would keep others from being told, and nobody is told about files.
			if !compatible {
				return httpapi.Invalid(map[string]string{"minorEdit": "This field isn't supported here."})
			}
		default:
			return httpapi.Fail(http.StatusBadRequest, "The form can have the fields file and comment.")
		}
	}
	if up.file == 0 {
		return httpapi.Invalid(map[string]string{"file": "Choose a file."})
	}
	return nil
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	purge := q.Bool("purge")
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.find(r, u, 0)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		mayPurge, err := pages.MayChange(r.Context(), tx, u.ID, a.page, access.Edit)
		if err != nil {
			return err
		}
		before, sql := "current", "UPDATE attachments SET status = 'trashed', modified_at = now() WHERE id = $1 AND status = $2"
		if purge {
			before, sql = "trashed", "DELETE FROM attachments WHERE id = $1 AND status = $2"
			if !mayPurge {
				return httpapi.Fail(http.StatusForbidden, "Only the owner of the page, or someone who administers the space, can delete a file for good.")
			}
		}
		done, err := tx.Exec(r.Context(), sql, a.id, before)
		if err == nil && done.RowsAffected() == 0 {
			if purge {
				return httpapi.Fail(http.StatusBadRequest, "Only a file in the trash can be deleted for good.")
			}
			return httpapi.Fail(http.StatusBadRequest, "The file is in the trash.")
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

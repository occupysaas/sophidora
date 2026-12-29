// Package comments keeps the comments on pages and on their text, and answers
// their operations: Confluence's, and our own with documents.
package comments

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/notifications"
	"github.com/occupysaas/sophidora/internal/pages"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

const (
	// maxStorage is the size of a comment in storage format.
	maxStorage = 256 << 10
	maxBody    = 2 << 20
	maxMessage = 1000
	// firstReplies is how many replies come with a thread.
	firstReplies = 20
)

// Service answers the operations on comments.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

// Routes adds the operations. Whoever can see a page can see its comments.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/footer-comments", accounts.Require(s.ofPage(false)))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/inline-comments", accounts.Require(s.ofPage(true)))
	mux.HandleFunc("POST /wiki/api/v2/footer-comments", accounts.Require(s.create(false)))
	mux.HandleFunc("POST /wiki/api/v2/inline-comments", accounts.Require(s.create(true)))
	mux.HandleFunc("GET /wiki/api/v2/footer-comments/{id}", accounts.Require(s.get(false)))
	mux.HandleFunc("GET /wiki/api/v2/inline-comments/{id}", accounts.Require(s.get(true)))
	mux.HandleFunc("PUT /wiki/api/v2/footer-comments/{id}", accounts.Require(s.update(false)))
	mux.HandleFunc("PUT /wiki/api/v2/inline-comments/{id}", accounts.Require(s.update(true)))
	mux.HandleFunc("DELETE /wiki/api/v2/footer-comments/{id}", accounts.Require(s.delete(false)))
	mux.HandleFunc("DELETE /wiki/api/v2/inline-comments/{id}", accounts.Require(s.delete(true)))
	mux.HandleFunc("GET /wiki/api/v2/footer-comments/{id}/children", accounts.Require(s.children(false)))
	mux.HandleFunc("GET /wiki/api/v2/inline-comments/{id}/children", accounts.Require(s.children(true)))
	s.ownRoutes(mux, accounts)
}

var (
	errMissing = httpapi.Fail(http.StatusNotFound, "The comment was not found.")
	errOld     = httpapi.Fail(http.StatusConflict, "Someone else changed this comment.")
	errAuthor  = httpapi.Fail(http.StatusForbidden, "Only the author can change a comment.")
	errNoText  = "The page doesn't have this text that many times."
)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type comment struct {
	id, page          int64
	parent, root      *int64
	inline            bool
	author, name      string
	created, modified time.Time
	version           int
	message           string
	document          []byte
	// Of the first comment in the thread.
	marker, selection string
	anchored          bool
	resolution        string
	resolver          *string
	resolvedAt        *time.Time
	replies           bool
}

const (
	columns = `SELECT c.id, c.page_id, c.parent_id, c.root_id, c.inline, replace(c.author_id::text, '-', ''), u.name, c.created_at, c.modified_at, c.version, c.message, c.document::text,
		coalesce(o.marker, ''), o.selection, o.anchored, o.resolution, replace(o.resolver_id::text, '-', ''), o.resolved_at, EXISTS (SELECT FROM comments r WHERE r.parent_id = c.id)`
	from = ` FROM comments c JOIN comments o ON o.id = coalesce(c.root_id, c.id) JOIN pages p ON p.id = c.page_id JOIN users u ON u.id = c.author_id WHERE` + access.VisiblePage
	// status is what Confluence calls the state of a comment on a text.
	status = "CASE WHEN o.resolution <> 'resolved' AND NOT o.anchored THEN 'dangling' ELSE o.resolution END"
)

func scan(row pgx.Row) (c comment, err error) {
	err = row.Scan(&c.id, &c.page, &c.parent, &c.root, &c.inline, &c.author, &c.name, &c.created, &c.modified, &c.version, &c.message, &c.document,
		&c.marker, &c.selection, &c.anchored, &c.resolution, &c.resolver, &c.resolvedAt, &c.replies)
	return c, err
}

// find reads a comment that the person can see. inline can be nil for either kind.
func find(ctx context.Context, db querier, person string, id int64, inline *bool) (comment, error) {
	c, err := scan(db.QueryRow(ctx, columns+from+" AND c.id = $2 AND ($3::boolean IS NULL OR c.inline = $3)", person, id, inline))
	if errors.Is(err, pgx.ErrNoRows) {
		err = errMissing
	}
	return c, err
}

func several(ctx context.Context, db querier, sql string, args ...any) ([]comment, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (comment, error) { return scan(row) })
}

func text(id int64) string { return strconv.FormatInt(id, 10) }

func textOf(id *int64) *string {
	if id == nil {
		return nil
	}
	t := text(*id)
	return &t
}

func (c comment) status() string {
	if c.resolution != "resolved" && !c.anchored {
		return "dangling"
	}
	return c.resolution
}

// answer is a comment as Confluence's API has it. Both kinds have the same fields,
// and one on a text has more.
func (s *Service) show(r *http.Request, u auth.User, c comment, body bool) (any, error) {
	base := s.Origin(r)
	out := api.InlineComment{
		Id: text(c.id), Status: "current", PageId: text(c.page), ParentCommentId: textOf(c.parent),
		Version:         api.Version{Number: c.version, AuthorId: c.author, CreatedAt: c.modified, Message: c.message},
		UnderscoreLinks: api.WebLinks{Base: &base, Webui: "/pages/" + text(c.page) + "?comment=" + text(c.id)},
	}
	if body {
		storage, err := pages.InStorage(r.Context(), s.DB, u.ID, c.page, c.document)
		if err != nil {
			return nil, err
		}
		out.Body.Storage = storage
	}
	if !c.inline {
		return api.FooterComment{Id: out.Id, Status: out.Status, PageId: out.PageId, ParentCommentId: out.ParentCommentId, Version: out.Version, Body: out.Body, UnderscoreLinks: out.UnderscoreLinks}, nil
	}
	out.Properties.InlineMarkerRef, out.Properties.InlineOriginalSelection = c.marker, c.selection
	out.ResolutionStatus = api.InlineCommentResolutionStatus(c.status())
	out.ResolutionLastModifierId, out.ResolutionLastModifiedAt = c.resolver, c.resolvedAt
	return out, nil
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, u auth.User, code int, id int64) error {
	c, err := find(r.Context(), s.DB, u.ID, id, nil)
	if err != nil {
		return err
	}
	out, err := s.show(r, u, c, true)
	if err != nil {
		return err
	}
	httpapi.JSON(w, code, out)
	return nil
}

func (s *Service) get(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := httpapi.PathID(r)
		if err != nil {
			return err
		}
		q := httpapi.ReadQuery(r)
		body := q.OneOf("body-format", "storage") != ""
		if err := q.Err(); err != nil {
			return err
		}
		c, err := find(r.Context(), s.DB, u.ID, id, &inline)
		if err != nil {
			return err
		}
		out, err := s.show(r, u, c, body)
		if err != nil {
			return err
		}
		httpapi.JSON(w, http.StatusOK, out)
		return nil
	}
}

func (s *Service) ofPage(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := httpapi.PathID(r)
		if err != nil {
			return err
		}
		q := httpapi.ReadQuery(r)
		var states []string
		if inline {
			states = q.Several("resolution-status", "open", "resolved", "reopened", "dangling")
		}
		return s.listed(w, r, u, q, states, func() error { return pages.CanSee(r.Context(), s.DB, u.ID, id) }, " AND c.page_id = $2 AND c.root_id IS NULL AND c.inline = $3", id, inline)
	}
}

func (s *Service) children(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := httpapi.PathID(r)
		if err != nil {
			return err
		}
		return s.listed(w, r, u, httpapi.ReadQuery(r), nil, func() error {
			_, err := find(r.Context(), s.DB, u.ID, id, &inline)
			return err
		}, " AND c.parent_id = $2 AND c.inline = $3", id, inline)
	}
}

// listed answers with a part of a list, sorted as q says. where uses $2 and $3.
func (s *Service) listed(w http.ResponseWriter, r *http.Request, u auth.User, q *httpapi.Query, states []string, check func() error, where string, id int64, inline bool) error {
	body := q.OneOf("body-format", "storage") != ""
	sort := q.OneOf("sort", "created-date", "-created-date", "modified-date", "-modified-date")
	if sort == "" {
		sort = "created-date"
	}
	limit, after := q.Int("limit", 25, 1, 250), q.Cursor(sort)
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
	if err := check(); err != nil {
		return err
	}
	by, down := strings.CutPrefix(sort, "-")
	column, compare, way := "c.created_at", ">", "ASC"
	if by == "modified-date" {
		column = "c.modified_at"
	}
	if down {
		compare, way = "<", "DESC"
	}
	found, err := several(r.Context(), s.DB, columns+from+where+" AND ($4::text[] IS NULL OR "+status+" = ANY($4)) AND (NOT $5 OR ("+column+", c.id) "+compare+" ($6::timestamptz, $7::bigint)) ORDER BY "+column+" "+way+", c.id "+way+" LIMIT $8",
		u.ID, id, inline, states, after != nil, start.Value, start.ID, limit+1)
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	if len(found) > limit {
		found = found[:limit]
		last := found[limit-1]
		value := last.created
		if by == "modified-date" {
			value = last.modified
		}
		next := q.Next(w, r, httpapi.Cursor{Sort: sort, Value: value.Format(time.RFC3339Nano), ID: last.id})
		links.Next = &next
	}
	results := make([]any, len(found))
	for i, c := range found {
		if results[i], err = s.show(r, u, c, body); err != nil {
			return err
		}
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
	return nil
}

// Selection is a text on a page: the time number Index that it is there, of Count.
type Selection struct {
	Text  string
	Index int
	Count int
}

// written is a new comment.
type written struct {
	page      int64
	parent    *int64
	inline    bool
	document  *storageformat.Node
	selection *Selection
}

func checkDocument(doc *storageformat.Node, field string, problems map[string]string) {
	switch {
	case problems[field] != "":
	case doc == nil:
		problems[field] = "Write something."
	default:
		if err := storageformat.Check(doc); err != nil {
			problems[field] = "It can't be stored: " + err.Error() + "."
		} else if storageformat.Empty(doc) {
			problems[field] = "Write something."
		} else if len(storageformat.ToStorage(doc)) > maxStorage {
			problems[field] = "A comment can have at most 256 KB."
		}
		links.Clean(doc)
	}
}

func checkMessage(message *string, problems map[string]string) string {
	if message == nil {
		return ""
	}
	if utf8.RuneCountInString(*message) > maxMessage || strings.ContainsRune(*message, 0) {
		problems["message"] = "It can have at most 1000 characters."
	}
	return *message
}

func inJSON(doc *storageformat.Node) (string, error) {
	data, err := json.Marshal(doc)
	return string(data), err
}

// changeDocument changes the newest text of a locked page without a new version.
func changeDocument(ctx context.Context, tx pgx.Tx, page int64, change func(*storageformat.Node) bool) (done bool, err error) {
	var data []byte
	if err := tx.QueryRow(ctx, "SELECT v.document::text FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = p.version WHERE p.id = $1", page).Scan(&data); err != nil {
		return false, err
	}
	doc := new(storageformat.Node)
	if err := json.Unmarshal(data, doc); err != nil {
		return false, err
	}
	if !change(doc) {
		return false, nil
	}
	text, err := inJSON(doc)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, "UPDATE page_versions v SET document = $2::text::jsonb FROM pages p WHERE p.id = $1 AND v.page_id = p.id AND v.number = p.version", page, text)
	return true, err
}

// add stores a comment. There is no such text on the page if it returns errGone.
func (s *Service) add(ctx context.Context, person string, n written) (id int64, err error) {
	document, err := inJSON(n.document)
	if err != nil {
		return 0, err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var root *int64
		if n.parent != nil {
			parent, err := find(ctx, tx, person, *n.parent, &n.inline)
			if err != nil {
				return err
			}
			if root = parent.root; root == nil {
				root = &parent.id
			}
			if n.page == 0 {
				n.page = parent.page
			} else if n.page != parent.page {
				return errMissing
			}
		}
		if _, err := pages.MayChange(ctx, tx, person, n.page, access.Comment); err != nil {
			return err
		}
		if root != nil {
			// It can have been deleted before the page was locked.
			if _, err := find(ctx, tx, person, *n.parent, nil); err != nil {
				return err
			}
		}
		marks, selection := n.inline && root == nil, ""
		if marks {
			selection = n.selection.Text
		}
		var marker *string
		err := tx.QueryRow(ctx, `INSERT INTO comments (page_id, parent_id, root_id, inline, author_id, document, selection, marker)
			VALUES ($1, $2, $3, $4, $5, $6::text::jsonb, $7, CASE WHEN $8 THEN gen_random_uuid()::text END) RETURNING id, marker`,
			n.page, n.parent, root, n.inline, person, document, selection, marks).Scan(&id, &marker)
		if err != nil {
			return err
		}
		if err := notifications.Commented(ctx, tx, person, n.page, id, []byte(document)); err != nil || !marks {
			return err
		}
		done, err := changeDocument(ctx, tx, n.page, func(doc *storageformat.Node) bool {
			return storageformat.MarkText(doc, *marker, n.selection.Text, n.selection.Index, n.selection.Count)
		})
		if err == nil && !done {
			err = errGone
		}
		return err
	})
	return id, err
}

var errGone = httpapi.Fail(http.StatusConflict, errNoText)

func (s *Service) create(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body api.InlineCommentCreate
		if inline {
			b, err := httpapi.ReadKnownUpTo[api.InlineCommentCreate](w, r, maxBody)
			if err != nil {
				return err
			}
			body = b
		} else {
			b, err := httpapi.ReadKnownUpTo[api.FooterCommentCreate](w, r, maxBody)
			if err != nil {
				return err
			}
			body.Body, body.PageId, body.ParentCommentId = b.Body, b.PageId, b.ParentCommentId
		}
		problems := map[string]string{}
		n := written{inline: inline, document: pages.ReadBody(&body.Body, problems)}
		checkDocument(n.document, "body", problems)
		if (body.PageId == nil) == (body.ParentCommentId == nil) {
			problems["pageId"] = "Send either a page or a comment to reply to."
		}
		for field, value := range map[string]*string{"pageId": body.PageId, "parentCommentId": body.ParentCommentId} {
			if value == nil {
				continue
			}
			id, ok := httpapi.ParseID(*value)
			if !ok {
				problems[field] = "It must be a number."
			}
			if field == "pageId" {
				n.page = id
			} else {
				n.parent = &id
			}
		}
		if inline && n.parent == nil {
			if at := body.InlineCommentProperties; at == nil || at.TextSelection == "" {
				problems["inlineCommentProperties"] = "Choose the text that the comment is about."
			} else {
				n.selection = &Selection{at.TextSelection, at.TextSelectionMatchIndex, at.TextSelectionMatchCount}
			}
		}
		if len(problems) > 0 {
			return httpapi.Invalid(problems)
		}
		id, err := s.add(r.Context(), u.ID, n)
		if errors.Is(err, errGone) {
			return httpapi.Invalid(map[string]string{"inlineCommentProperties": errNoText})
		}
		if err != nil {
			return err
		}
		return s.answer(w, r, u, http.StatusCreated, id)
	}
}

// change runs do with a comment whose page is locked. The person may comment there.
// moderates says whether they own the page or administer its space.
func (s *Service) change(r *http.Request, u auth.User, inline *bool, do func(tx pgx.Tx, c comment, moderates bool) error) (int64, error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return 0, err
	}
	return id, pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		c, err := find(r.Context(), tx, u.ID, id, inline)
		if err != nil {
			return err
		}
		moderates, err := pages.MayChange(r.Context(), tx, u.ID, c.page, access.Comment)
		if err != nil {
			return err
		}
		// Again, now that nobody else can change it.
		if c, err = find(r.Context(), tx, u.ID, id, inline); err != nil {
			return err
		}
		return do(tx, c, moderates)
	})
}

func rewrite(ctx context.Context, tx pgx.Tx, u auth.User, c comment, doc *storageformat.Node, message string) error {
	if c.author != strings.ReplaceAll(u.ID, "-", "") {
		return errAuthor
	}
	document, err := inJSON(doc)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE comments SET document = $2::text::jsonb, message = $3, version = version + 1, modified_at = now() WHERE id = $1", c.id, document, message)
	if err != nil {
		return err
	}
	return notifications.CommentEdited(ctx, tx, u.ID, c.page, c.id, []byte(document), c.document)
}

// resolve sets the state of a thread. Nothing changes if it has that already.
func resolve(ctx context.Context, tx pgx.Tx, u auth.User, c comment, resolved bool) error {
	if !c.inline || c.root != nil {
		return httpapi.Fail(http.StatusBadRequest, "Only the first comment on a text can be resolved.")
	}
	if resolved == (c.resolution == "resolved") {
		return nil
	}
	to := "reopened"
	if resolved {
		to = "resolved"
	}
	_, err := tx.Exec(ctx, "UPDATE comments SET resolution = $2, resolver_id = $3, resolved_at = now() WHERE id = $1", c.id, to, u.ID)
	return err
}

func (s *Service) update(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		var body api.InlineCommentUpdate
		if inline {
			b, err := httpapi.ReadKnownUpTo[api.InlineCommentUpdate](w, r, maxBody)
			if err != nil {
				return err
			}
			body = b
		} else {
			b, err := httpapi.ReadKnownUpTo[api.FooterCommentUpdate](w, r, maxBody)
			if err != nil {
				return err
			}
			body.Body, body.Version = &b.Body, b.Version
		}
		problems := map[string]string{}
		message := checkMessage(body.Version.Message, problems)
		var doc *storageformat.Node
		if body.Body != nil {
			doc = pages.ReadBody(body.Body, problems)
			checkDocument(doc, "body", problems)
		} else if body.Resolved == nil {
			problems["body"] = "Send a new text, or resolved."
		}
		if len(problems) > 0 {
			return httpapi.Invalid(problems)
		}
		id, err := s.change(r, u, &inline, func(tx pgx.Tx, c comment, _ bool) error {
			if body.Version.Number != c.version+1 {
				return errOld
			}
			if doc != nil {
				if err := rewrite(r.Context(), tx, u, c, doc, message); err != nil {
					return err
				}
			} else if _, err := tx.Exec(r.Context(), "UPDATE comments SET message = $2, version = version + 1, modified_at = now() WHERE id = $1", c.id, message); err != nil {
				return err
			}
			if body.Resolved == nil {
				return nil
			}
			return resolve(r.Context(), tx, u, c, *body.Resolved)
		})
		if err != nil {
			return err
		}
		return s.answer(w, r, u, http.StatusOK, id)
	}
}

// delete is for good. An author can't take the replies of others along.
func (s *Service) delete(inline bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		_, err := s.change(r, u, &inline, func(tx pgx.Tx, c comment, moderates bool) error {
			if !moderates {
				if c.author != strings.ReplaceAll(u.ID, "-", "") {
					return httpapi.Fail(http.StatusForbidden, "Only the author, the owner of the page, or someone who administers the space, can delete a comment.")
				}
				if c.replies {
					return httpapi.Fail(http.StatusForbidden, "This comment has replies. Only the owner of the page, or someone who administers the space, can delete it.")
				}
			}
			if c.inline && c.root == nil {
				if _, err := changeDocument(r.Context(), tx, c.page, func(doc *storageformat.Node) bool {
					storageformat.Unmark(doc, c.marker)
					return true
				}); err != nil {
					return err
				}
			}
			_, err := tx.Exec(r.Context(), "DELETE FROM comments WHERE id = $1", c.id)
			return err
		})
		if err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

var kinds = []string{"footer", "inline"}

func kindOf(inline bool) string {
	if inline {
		return kinds[1]
	}
	return kinds[0]
}

func validKind(kind string) bool { return slices.Contains(kinds, kind) }

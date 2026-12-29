// Package pages keeps the pages of each space, their tree and their versions.
package pages

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/notifications"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

const (
	// maxStorage is the size of a page in storage format. A document is larger,
	// because it names each part.
	maxStorage  = 5 << 20
	maxBody     = 20 << 20
	maxMessage  = 1000
	maxCopied   = 1000
	maxInAnswer = 20 << 20
)

// Service answers the operations on pages.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

// Routes adds the operations. Each checks the rights in the page's space
// and its restrictions.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	s.historyRoutes(mux, accounts)
	s.removedRoutes(mux, accounts)
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/restrictions", accounts.Require(s.getRestrictions))
	mux.HandleFunc("PUT "+auth.Path+"/pages/{id}/restrictions", accounts.Require(s.setRestrictions))
	mux.HandleFunc("GET /wiki/api/v2/pages", accounts.Require(s.list))
	mux.HandleFunc("GET /wiki/api/v2/spaces/{id}/pages", accounts.Require(s.listInSpace))
	mux.HandleFunc("POST /wiki/api/v2/pages", accounts.Require(s.create))
	mux.HandleFunc("POST "+auth.Path+"/pages", accounts.Require(s.createDocument))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT /wiki/api/v2/pages/{id}", accounts.Require(s.update))
	mux.HandleFunc("PUT /wiki/api/v2/pages/{id}/title", accounts.Require(s.rename))
	mux.HandleFunc("DELETE /wiki/api/v2/pages/{id}", accounts.Require(s.delete))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/direct-children", accounts.Require(s.children))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/ancestors", accounts.Require(s.ancestors))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/descendants", accounts.Require(s.descendants))
	mux.HandleFunc("GET /wiki/api/v2/labels/{id}/pages", accounts.Require(s.withLabel))
	mux.HandleFunc("GET "+auth.Path+"/spaces/{id}/tree", accounts.Require(s.tree))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/document", accounts.Require(s.getDocument))
	mux.HandleFunc("PUT "+auth.Path+"/pages/{id}/document", accounts.Require(s.saveDocument))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/move", accounts.Require(s.move))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/copy", accounts.Require(s.copy))
}

var (
	errMissing = httpapi.Fail(http.StatusNotFound, "The page was not found.")
	errSpace   = httpapi.Fail(http.StatusNotFound, "The space was not found.")
	errOld     = httpapi.Fail(http.StatusConflict, "Someone else published a newer version of this page.")
	errTrashed = httpapi.Fail(http.StatusBadRequest, "The page is in the trash.")

	errNotTrashed = httpapi.Fail(http.StatusBadRequest, "Only a page in the trash can be deleted for good.")
	errNotOwner   = httpapi.Fail(http.StatusForbidden, "Only the owner of the page, or someone who administers the space, can delete it for good.")
)

// querier is the pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// page is a row of pages with one of its versions.
type page struct {
	id, space int64
	parent    *int64
	status    string
	place     int64
	latest    int // the number of the newest version
	author    string
	owner     string
	created   time.Time
	modified  time.Time
	title     string // of the version
	version   api.Version
	document  []byte // only if it was asked for
}

const columns = `p.id, p.space_id, p.parent_id, p.status, p.place, p.version, replace(p.author_id::text, '-', ''), replace(p.owner_id::text, '-', ''),
	p.created_at, p.modified_at, v.title, v.number, replace(v.author_id::text, '-', ''), v.created_at, v.message, v.minor`

// from needs a condition on v.number.
const from = " FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = "

func scan(row pgx.Row, document bool) (*page, error) {
	var p page
	to := []any{&p.id, &p.space, &p.parent, &p.status, &p.place, &p.latest, &p.author, &p.owner, &p.created, &p.modified,
		&p.title, &p.version.Number, &p.version.AuthorId, &p.version.CreatedAt, &p.version.Message, &p.version.MinorEdit}
	if document {
		to = append(to, &p.document)
	}
	if err := row.Scan(to...); err != nil {
		return nil, err
	}
	return &p, nil
}

func picked(document bool) string {
	if document {
		return "SELECT " + columns + ", v.document::text"
	}
	return "SELECT " + columns
}

const visible = access.VisiblePage

// find reads a page that person can see, with its newest version. lock is empty
// or a locking clause.
func find(ctx context.Context, db querier, person string, id int64, document bool, lock string) (*page, error) {
	p, err := scan(db.QueryRow(ctx, picked(document)+from+"p.version WHERE p.id = $2 AND"+visible+lock, person, id), document)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errMissing
	}
	return p, err
}

// CanSee returns an error if the person can't see a page.
func CanSee(ctx context.Context, db querier, person string, id int64) error {
	_, err := find(ctx, db, person, id, false, "")
	return err
}

// MayChange returns an error if the person can't change what belongs to a page,
// with a right in its space. In a transaction the page stays locked. purges says
// whether they may also delete things for good.
func MayChange(ctx context.Context, db querier, person string, id int64, right access.Right) (purges bool, err error) {
	p, err := find(ctx, db, person, id, false, " FOR UPDATE OF p")
	if err != nil {
		return false, err
	}
	rights, err := access.Require(ctx, db, person, p.space, right, errMissing)
	if err != nil {
		return false, err
	}
	if right != access.Comment { // whoever sees a page can talk about it
		if may, err := mayEdit(ctx, db, person, id); err != nil {
			return false, err
		} else if !may {
			return false, errRestricted
		}
	}
	if err := inUse(p); err != nil {
		return false, err
	}
	return p.owner == person || rights.Has(access.Administer), nil
}

func findVersion(ctx context.Context, db querier, person string, id int64, number int, document bool) (*page, error) {
	p, err := scan(db.QueryRow(ctx, picked(document)+from+"$3 WHERE p.id = $2 AND"+visible, person, id, number), document)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errVersion
	}
	return p, err
}

func text(id int64) string { return strconv.FormatInt(id, 10) }

func textOf(id *int64) *string {
	if id == nil {
		return nil
	}
	t := text(*id)
	return &t
}

// show is the page as Confluence's API has it. With its document it has a body.
func (s *Service) show(r *http.Request, u auth.User, p *page) (api.Page, error) {
	base := s.Origin(r)
	out := api.Page{
		Id: text(p.id), SpaceId: text(p.space), Status: api.PageStatus(p.status), Title: p.title, ParentId: textOf(p.parent), Position: int(p.place),
		AuthorId: p.author, OwnerId: p.owner, CreatedAt: p.created, Version: p.version,
		UnderscoreLinks: api.WebLinks{Base: &base, Webui: "/pages/" + text(p.id)},
	}
	if p.parent != nil {
		kind := api.PageParentType("page")
		out.ParentType = &kind
	}
	if p.document != nil {
		var err error
		if out.Body.Storage, err = InStorage(r.Context(), s.DB, u.ID, p.id, p.document); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, u auth.User, status int, p *page) error {
	out, err := s.show(r, u, p)
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, out)
	return nil
}

// written answers with a page that was just written, and its text. There is no
// parameter to ask for that, and programs expect it.
func (s *Service) written(w http.ResponseWriter, r *http.Request, u auth.User, id int64) error {
	p, err := find(r.Context(), s.DB, u.ID, id, true, "")
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, p)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	body := q.OneOf("body-format", "storage") != ""
	number := q.Int("version", 0, 1, 1<<31-1)
	q.Refuse("get-draft", "Drafts aren't supported yet.")
	if err := q.Err(); err != nil {
		return err
	}
	var p *page
	if number == 0 {
		p, err = find(r.Context(), s.DB, u.ID, id, body, "")
	} else {
		p, err = findVersion(r.Context(), s.DB, u.ID, id, number, body)
	}
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, p)
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	return s.listed(w, r, u, q, q.IDs("id", 250), q.IDs("space-id", 100), false, nil)
}

// withLabel lists the current pages with a label. One that is only on pages that
// the person can't see doesn't exist for them.
func (s *Service) withLabel(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	var found bool
	err = s.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM page_labels l JOIN pages p ON p.id = l.page_id WHERE l.id = $2 AND p.status = 'current' AND"+visible+")", u.ID, id).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return httpapi.Fail(http.StatusNotFound, "The label was not found.")
	}
	q := httpapi.ReadQuery(r)
	return s.listed(w, r, u, q, nil, q.IDs("space-id", 100), false, &id)
}

func (s *Service) listInSpace(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := s.space(r, u)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	return s.listed(w, r, u, q, nil, []int64{id}, q.OneOf("depth", "all", "root") == "root", nil)
}

// space reads the space in the path, which the person must be able to see.
func (s *Service) space(r *http.Request, u auth.User) (int64, error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return 0, err
	}
	_, err = access.Require(r.Context(), s.DB, u.ID, id, access.View, errSpace)
	return id, err
}

// sorts has the column for each way to sort, and what a cursor remembers of it.
var sorts = map[string]struct {
	column, kind string
	value        func(*page) string
}{
	"id":            {"''::text", "text", func(*page) string { return "" }},
	"title":         {"p.title", "text", func(p *page) string { return p.title }},
	"created-date":  {"p.created_at", "timestamptz", func(p *page) string { return p.created.Format(time.RFC3339Nano) }},
	"modified-date": {"p.modified_at", "timestamptz", func(p *page) string { return p.modified.Format(time.RFC3339Nano) }},
}

func (s *Service) listed(w http.ResponseWriter, r *http.Request, u auth.User, q *httpapi.Query, ids, spaces []int64, top bool, label *int64) error {
	statuses := []string{"current"}
	if label != nil {
		// It has no parameters for the status and the title.
	} else if statuses = q.Several("status", "current", "archived", "trashed", "draft"); statuses == nil {
		statuses = []string{"current", "archived"}
	}
	var title *string
	if label == nil && q.Has("title") {
		t := q.Text("title")
		title = &t
	}
	sort := q.OneOf("sort", "id", "-id", "created-date", "-created-date", "modified-date", "-modified-date", "title", "-title")
	if sort == "" {
		sort = "id"
	}
	body, limit := q.OneOf("body-format", "storage") != "", q.Int("limit", 25, 1, 250)
	name, down := strings.CutPrefix(sort, "-")
	by := sorts[name]
	after := q.Cursor(sort)
	if after != nil && by.kind == "timestamptz" {
		if _, err := time.Parse(time.RFC3339Nano, after.Value); err != nil {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	args := []any{u.ID, ids, spaces, statuses, title, top, limit + 1, label}
	compare, way, start := ">", "ASC", ""
	if down {
		compare, way = "<", "DESC"
	}
	if after != nil {
		start = " AND (" + by.column + ", p.id) " + compare + " ($9::" + by.kind + ", $10::bigint)"
		args = append(args, after.Value, after.ID)
	}
	rows, err := s.DB.Query(r.Context(), picked(body)+from+`p.version
		WHERE`+visible+` AND ($2::bigint[] IS NULL OR p.id = ANY($2)) AND ($3::bigint[] IS NULL OR p.space_id = ANY($3)) AND p.status = ANY($4)
		AND ($5::text IS NULL OR p.title = $5) AND (NOT $6 OR p.parent_id IS NULL)
		AND ($8::bigint IS NULL OR p.id IN (SELECT page_id FROM page_labels WHERE id = $8))`+start+
		" ORDER BY "+by.column+" "+way+", p.id "+way+" LIMIT $7", args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	base := s.Origin(r)
	answer := api.Pages{Results: []api.Page{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	// The links in them are looked up later, when this query is done. Otherwise
	// each request would need two connections, and many could wait for each other.
	var found []*page
	size := 0
	for rows.Next() {
		p, err := scan(rows, body)
		if err != nil {
			return err
		}
		// Long pages make a shorter part, so that one answer never fills the memory.
		size += len(p.document)
		if n := len(found); n == limit || n > 0 && size > maxInAnswer {
			last := found[n-1]
			next := q.Next(w, r, httpapi.Cursor{Sort: sort, Value: by.value(last), ID: last.id})
			answer.UnderscoreLinks.Next = &next
			break
		}
		found = append(found, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range found {
		out, err := s.show(r, u, p)
		if err != nil {
			return err
		}
		answer.Results = append(answer.Results, out)
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// CheckTitle trims and checks a page title.
func CheckTitle(title string, problems map[string]string) string {
	return checkTitle(title, problems)
}

// CheckMessage checks a version message.
func CheckMessage(message *string, problems map[string]string) string {
	return checkMessage(message, problems)
}

func checkTitle(title string, problems map[string]string) string {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 255 {
		problems["title"] = "Enter a title of up to 255 characters."
	}
	return title
}

func checkMessage(message *string, problems map[string]string) string {
	if message == nil {
		return ""
	}
	if utf8.RuneCountInString(*message) > maxMessage {
		problems["message"] = "It can have at most 1000 characters."
	}
	return *message
}

// titleTaken turns a second page with the same title into a message.
func titleTaken(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "pages_title" {
		return httpapi.Invalid(map[string]string{"title": "Another page in this space has this title."})
	}
	return err
}

// ReadBody turns the body that a program sent into a document.
func ReadBody(body *api.BodyWrite, problems map[string]string) *storageformat.Node {
	source := ""
	switch {
	case body == nil:
	case body.Storage != nil && body.Storage.Representation == "storage" && body.Value == nil:
		source = body.Storage.Value
	case body.Storage == nil && body.Value != nil && body.Representation != nil && *body.Representation == "storage":
		source = *body.Value
	default:
		problems["body"] = "Send storage format."
	}
	if len(source) > maxStorage {
		problems["body"] = "A page can have at most 5 MB."
		return nil
	}
	if !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		problems["body"] = "It has characters that can't be stored."
		return nil
	}
	return storageformat.ToDoc(source)
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	top := q.Bool("root-level")
	q.Refuse("private", "Private pages aren't supported yet.")
	if err := q.Err(); err != nil {
		return err
	}
	body, err := httpapi.ReadKnownUpTo[api.PageCreate](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if body.Status != nil && *body.Status != "current" {
		problems["status"] = "Only current pages can be created yet."
	}
	title := ""
	if body.Title != nil {
		title = *body.Title
	}
	title = checkTitle(title, problems)
	space, ok := httpapi.ParseID(body.SpaceId)
	if !ok {
		problems["spaceId"] = "It must be a number."
	}
	parent, err := optionalID("parentId", body.ParentId, problems)
	if err != nil {
		return err
	}
	if top && parent != nil {
		problems["parentId"] = "Leave it out for a page at the top."
	}
	doc := ReadBody(body.Body, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.insert(r, u, space, parent, top, title, doc)
	if err != nil {
		return err
	}
	return s.written(w, r, u, p.id)
}

// createDocument makes a page with a text from the editor, such as a template's.
func (s *Service) createDocument(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadUpTo[struct {
		SpaceID  string
		ParentID *string
		Title    string
		Document *storageformat.Node
	}](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	title := checkTitle(body.Title, problems)
	space, ok := httpapi.ParseID(body.SpaceID)
	if !ok {
		problems["spaceId"] = "It must be a number."
	}
	parent, err := optionalID("parentId", body.ParentID, problems)
	if err != nil {
		return err
	}
	CheckDocument(body.Document, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.insert(r, u, space, parent, parent == nil, title, body.Document)
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusCreated, p)
}

// Create makes a page in space and returns its id. Without a parent it is below
// the home page, or at the top if top is true. If also isn't nil, it runs with the
// new page before anyone sees it, and there is no page if it fails.
func Create(ctx context.Context, db *pgxpool.Pool, u auth.User, space int64, parent *int64, top bool, title string, doc *storageformat.Node, also func(tx pgx.Tx, id int64) error) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		home, err := lockSpace(ctx, tx, space)
		if err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.ID, space, access.Create, errNoSpace); err != nil {
			return err
		}
		if parent == nil && !top {
			parent = home
		}
		if err := checkParent(ctx, tx, u.ID, space, 0, parent); err != nil {
			return err
		}
		if id, err = add(ctx, tx, space, parent, title, doc, u.ID); err != nil || also == nil {
			return err
		}
		return also(tx, id)
	})
	return id, titleTaken(err)
}

// insert makes a page. Without a parent it is below the home page, or at the top.
func (s *Service) insert(r *http.Request, u auth.User, space int64, parent *int64, top bool, title string, doc *storageformat.Node) (*page, error) {
	id, err := Create(r.Context(), s.DB, u, space, parent, top, title, doc, nil)
	if err != nil {
		return nil, err
	}
	return find(r.Context(), s.DB, u.ID, id, false, "")
}

func optionalID(field string, value *string, problems map[string]string) (*int64, error) {
	if value == nil {
		return nil, nil
	}
	id, ok := httpapi.ParseID(*value)
	if !ok {
		problems[field] = "It must be a number."
	}
	return &id, nil
}

// add makes a page the last one below its parent. The space must be locked.
func add(ctx context.Context, tx pgx.Tx, space int64, parent *int64, title string, doc *storageformat.Node, user string) (id int64, err error) {
	document, err := json.Marshal(doc)
	if err != nil {
		return 0, err
	}
	place, err := lastPlace(ctx, tx, space, parent)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO pages (space_id, parent_id, title, place, author_id, owner_id) VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`,
		space, parent, title, place, user).Scan(&id)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO page_versions (page_id, number, title, document, author_id) VALUES ($1, 1, $2, $3::text::jsonb, $4)", id, title, string(document), user)
	if err != nil {
		return 0, err
	}
	if err := links.Index(ctx, tx, id); err != nil {
		return 0, err
	}
	return id, notifications.Published(ctx, tx, user, id, false)
}

// AddHome gives a new space its first page.
func AddHome(ctx context.Context, tx pgx.Tx, space int64, title, user string) error {
	id, err := add(ctx, tx, space, nil, title, &storageformat.Node{Type: "doc"}, user)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE spaces SET homepage_id = $2 WHERE id = $1", space, id)
	return err
}

// publish adds a version to a locked page. Without a document it keeps the one it has.
func publish(ctx context.Context, tx pgx.Tx, p *page, title string, doc *storageformat.Node, message, user string) error {
	return publishFrom(ctx, tx, p, p.latest, title, doc, message, false, user)
}

// publishFrom is publish with the document of version number, if there is no other.
func publishFrom(ctx context.Context, tx pgx.Tx, p *page, number int, title string, doc *storageformat.Node, message string, minor bool, user string) error {
	doc, err := keepComments(ctx, tx, p, number, doc)
	if err != nil {
		return err
	}
	var document *string
	if doc != nil {
		data, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		text := string(data)
		document = &text
	}
	_, err = tx.Exec(ctx, `INSERT INTO page_versions (page_id, number, title, document, author_id, message, minor)
		SELECT $1, $2::integer + 1, $3, coalesce($4::text::jsonb, document), $5, $6, $8 FROM page_versions WHERE page_id = $1 AND number = $7`,
		p.id, p.latest, title, document, user, message, number, minor)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE pages SET version = version + 1, title = $2, modified_at = now() WHERE id = $1", p.id, title); err != nil {
		return err
	}
	if doc == nil && number == p.latest {
		err = links.Same(ctx, tx, p.id)
	} else {
		err = links.Index(ctx, tx, p.id)
	}
	if err != nil {
		return err
	}
	return notifications.Published(ctx, tx, user, p.id, minor)
}

// keepComments keeps the comments on their text when a page gets the document of
// version number, or doc if there is one. It returns what to store, or nil for
// the document of that version as it is.
func keepComments(ctx context.Context, tx pgx.Tx, p *page, number int, doc *storageformat.Node) (*storageformat.Node, error) {
	if doc == nil && number == p.latest {
		return nil, nil
	}
	rows, err := tx.Query(ctx, "SELECT marker FROM comments WHERE page_id = $1 AND marker IS NOT NULL", p.id)
	if err != nil {
		return nil, err
	}
	markers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(markers) == 0 {
		return doc, err
	}
	read := func(number int) (*storageformat.Node, error) {
		var data []byte
		if err := tx.QueryRow(ctx, "SELECT document::text FROM page_versions WHERE page_id = $1 AND number = $2", p.id, number).Scan(&data); err != nil {
			return nil, err
		}
		out := new(storageformat.Node)
		return out, json.Unmarshal(data, out)
	}
	before, err := read(p.latest)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		if doc, err = read(number); err != nil {
			return nil, err
		}
	}
	storageformat.KeepMarks(before, doc, markers)
	there := []string{}
	for marker := range storageformat.Marked(doc) {
		there = append(there, marker)
	}
	_, err = tx.Exec(ctx, "UPDATE comments SET anchored = marker = ANY($2) WHERE page_id = $1 AND marker IS NOT NULL AND anchored <> (marker = ANY($2))", p.id, there)
	return doc, err
}

// changeByID runs do with the locked page and its locked space.
func changeByID(ctx context.Context, db *pgxpool.Pool, u auth.User, id int64, right access.Right, do func(tx pgx.Tx, p *page, rights access.Rights) error) (*page, error) {
	var p *page
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Always the space first, so that two requests don't wait for each other.
		var space int64
		err := tx.QueryRow(ctx, "SELECT space_id FROM pages WHERE id = $1", id).Scan(&space)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMissing
		}
		if err != nil {
			return err
		}
		if _, err := lockSpace(ctx, tx, space); err != nil {
			return err
		}
		// First whether they can see it: anything else would say that it is there.
		if p, err = find(ctx, tx, u.ID, id, false, " FOR UPDATE OF p"); err != nil {
			return err
		}
		rights, err := access.Require(ctx, tx, u.ID, space, right, errMissing)
		if err != nil {
			return err
		}
		if right == access.Edit || right == access.Delete {
			if may, err := mayEdit(ctx, tx, u.ID, id); err != nil {
				return err
			} else if !may {
				return errRestricted
			}
		}
		if err := do(tx, p, rights); err != nil {
			return err
		}
		p, err = find(ctx, tx, u.ID, id, false, "")
		if err == errMissing { // do deleted it
			return nil
		}
		return err
	})
	return p, titleTaken(err)
}

// change runs do with the locked page and its locked space, and answers with the
// page as it is then. The person needs right in the space.
func (s *Service) change(r *http.Request, u auth.User, right access.Right, do func(tx pgx.Tx, p *page, rights access.Rights) error) (*page, error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return nil, err
	}
	return changeByID(r.Context(), s.DB, u, id, right, do)
}

// Update publishes a new version of page id, enforcing edit rights, restrictions,
// and version conflict checks. If also isn't nil, it runs in the same transaction,
// and nothing changes if it fails.
func Update(ctx context.Context, db *pgxpool.Pool, u auth.User, id int64, expectedVersion int, title string, doc *storageformat.Node, message string, minor bool, spaceKey *string, parent *int64, also func(tx pgx.Tx) error) error {
	_, err := changeByID(ctx, db, u, id, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if expectedVersion != p.latest+1 {
			return errOld
		}
		if spaceKey != nil {
			var actual string
			if err := tx.QueryRow(ctx, "SELECT key FROM spaces WHERE id = $1", p.space).Scan(&actual); err != nil {
				return err
			}
			if !strings.EqualFold(*spaceKey, actual) {
				return httpapi.Invalid(map[string]string{"space": "A page can't move to another space here."})
			}
		}
		if parent != nil && (p.parent == nil || *parent != *p.parent) {
			if err := checkParent(ctx, tx, u.ID, p.space, p.id, parent); err != nil {
				return err
			}
			place, err := lastPlace(ctx, tx, p.space, parent)
			if err != nil {
				return err
			}
			if err := put(ctx, tx, p.id, parent, place); err != nil {
				return err
			}
		}
		if err := publishFrom(ctx, tx, p, p.latest, title, doc, message, minor, u.ID); err != nil || also == nil {
			return err
		}
		return also(tx)
	})
	return err
}

// Delete moves page id to the trash, or purges a trashed page permanently.
func Delete(ctx context.Context, db *pgxpool.Pool, u auth.User, id int64, purge bool) error {
	_, err := changeByID(ctx, db, u, id, access.Delete, func(tx pgx.Tx, p *page, rights access.Rights) error {
		if !purge {
			if p.status == "trashed" {
				return errTrashed
			}
			return takeAway(ctx, tx, p, "trashed", false, u.ID)
		}
		if p.status != "trashed" {
			return errNotTrashed
		}
		// This can't be undone, so not everyone may.
		if p.owner != u.ID && !rights.Has(access.Administer) {
			return errNotOwner
		}
		return forGood(ctx, tx, p, []int64{p.id})
	})
	return err
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadKnownUpTo[api.PageUpdate](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if body.Id != r.PathValue("id") {
		problems["id"] = "It must be the page in the address."
	}
	if body.Status != "current" {
		problems["status"] = "Only current pages can be changed yet."
	}
	title, message := checkTitle(body.Title, problems), checkMessage(body.Version.Message, problems)
	if body.Version.CreatedAt != nil || body.Version.AuthorId != nil {
		problems["version"] = "The server sets createdAt and authorId."
	}
	parent, err := optionalID("parentId", body.ParentId, problems)
	if err != nil {
		return err
	}
	doc := ReadBody(&body.Body, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, rights access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if body.Version.Number != p.latest+1 {
			return errOld
		}
		if body.SpaceId != nil && *body.SpaceId != text(p.space) {
			return httpapi.Invalid(map[string]string{"spaceId": "A page can't move to another space here."})
		}
		if body.OwnerId != nil && *body.OwnerId != p.owner {
			// The owner can delete a page for good.
			if p.owner != u.ID && !rights.Has(access.Administer) {
				return httpapi.Fail(http.StatusForbidden, "Only the owner of the page, or someone who administers the space, can choose another owner.")
			}
			done, err := tx.Exec(r.Context(), `UPDATE pages SET owner_id = u.id FROM users u
				WHERE pages.id = $1 AND replace(u.id::text, '-', '') = $2 AND u.active`, p.id, *body.OwnerId)
			if err != nil {
				return err
			}
			if done.RowsAffected() == 0 {
				return httpapi.Invalid(map[string]string{"ownerId": "Choose someone with an active account."})
			}
		}
		if parent != nil && (p.parent == nil || *parent != *p.parent) {
			if err := checkParent(r.Context(), tx, u.ID, p.space, p.id, parent); err != nil {
				return err
			}
			place, err := lastPlace(r.Context(), tx, p.space, parent)
			if err != nil {
				return err
			}
			if err := put(r.Context(), tx, p.id, parent, place); err != nil {
				return err
			}
		}
		return publishFrom(r.Context(), tx, p, p.latest, title, doc, message, body.Version.MinorEdit != nil && *body.Version.MinorEdit, u.ID)
	})
	if err != nil {
		return err
	}
	return s.written(w, r, u, p.id)
}

func (s *Service) rename(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadKnown[api.PageTitle](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if body.Status != "current" {
		problems["status"] = "Only current pages can be changed yet."
	}
	title := checkTitle(body.Title, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if title == p.title {
			return nil
		}
		return publish(r.Context(), tx, p, title, nil, "", u.ID)
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, p)
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	purge := q.Bool("purge")
	q.Refuse("draft", "Drafts aren't supported yet.")
	if err := q.Err(); err != nil {
		return err
	}
	_, err := s.change(r, u, access.Delete, func(tx pgx.Tx, p *page, rights access.Rights) error {
		if !purge {
			if p.status == "trashed" {
				return errTrashed
			}
			return takeAway(r.Context(), tx, p, "trashed", false, u.ID)
		}
		if p.status != "trashed" {
			return errNotTrashed
		}
		// This can't be undone, so not everyone may.
		if p.owner != u.ID && !rights.Has(access.Administer) {
			return errNotOwner
		}
		return forGood(r.Context(), tx, p, []int64{p.id})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// document is a page for our own editor.
type document struct {
	ID       string          `json:"id"`
	SpaceID  string          `json:"spaceId"`
	Title    string          `json:"title"`
	Version  api.Version     `json:"version"`
	Document json.RawMessage `json:"document"`
	// What the person who asks may do. Nothing in the trash can be changed.
	CanEdit   bool `json:"canEdit"`
	CanCreate bool `json:"canCreate"`
	CanDelete bool `json:"canDelete"`
	// CanBringBack is only for a page in the trash or the archive.
	CanBringBack bool `json:"canBringBack"`
	// CanComment doesn't depend on the restriction for editing.
	CanComment bool `json:"canComment"`
	// Comments are the open ones on its text.
	Comments []api.CommentMarker `json:"comments"`
	Labels   []string            `json:"labels"`
	// view if only some people can see it, also because of a page above.
	Restriction string `json:"restriction"`
	// Only the operation that reads a page fills it in.
	DraftSavedAt *time.Time `json:"draftSavedAt,omitempty"`
}

// answerDocument sends a page that was read with its document.
func (s *Service) answerDocument(w http.ResponseWriter, r *http.Request, u auth.User, p *page, draft *time.Time) error {
	rights, err := access.In(r.Context(), s.DB, u.ID, p.space)
	if err != nil {
		return err
	}
	may, err := mayEdit(r.Context(), s.DB, u.ID, p.id)
	if err != nil {
		return err
	}
	can := func(right access.Right) bool {
		return p.status == "current" && rights.Has(right) && (may || right == access.Create || right == access.Comment)
	}
	var restriction string
	err = s.DB.QueryRow(r.Context(), `WITH RECURSIVE up AS (
			SELECT id, parent_id, restriction FROM pages WHERE id = $1
			UNION SELECT p.id, p.parent_id, p.restriction FROM pages p JOIN up ON p.id = up.parent_id)
		SELECT CASE WHEN bool_or(restriction = 'view') THEN 'view' ELSE coalesce(max(restriction) FILTER (WHERE id = $1), 'none') END FROM up`, p.id).Scan(&restriction)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, marker FROM comments WHERE page_id = $1 AND marker IS NOT NULL AND anchored AND resolution <> 'resolved' ORDER BY id", p.id)
	if err != nil {
		return err
	}
	comments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.CommentMarker])
	if err != nil {
		return err
	}
	if comments == nil {
		comments = []api.CommentMarker{}
	}
	rows, err = s.DB.Query(r.Context(), "SELECT name FROM page_labels WHERE page_id = $1 ORDER BY name", p.id)
	if err != nil {
		return err
	}
	labels, err := pgx.AppendRows([]string{}, rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	data, err := WithContent(r.Context(), s.DB, u.ID, p.id, p.document)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, document{text(p.id), text(p.space), p.title, p.version, data, can(access.Edit), can(access.Create), can(access.Delete), p.status != "current" && may && rights.Has(access.Delete), can(access.Comment), comments, labels, restriction, draft})
	return nil
}

func (s *Service) answerNewest(w http.ResponseWriter, r *http.Request, u auth.User, id int64) error {
	p, err := find(r.Context(), s.DB, u.ID, id, true, "")
	if err != nil {
		return err
	}
	return s.answerDocument(w, r, u, p, nil)
}

// WithContent is a stored document of a page as person reads it. Its links lead
// somewhere, and an empty one has a list of parts: it is stored without one, but
// editors need it.
func WithContent(ctx context.Context, db *pgxpool.Pool, person string, page int64, document []byte) (json.RawMessage, error) {
	document, err := links.Fill(ctx, db, person, page, document)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(document, &doc); err != nil {
		return nil, err
	}
	if doc.Content == nil {
		doc.Content = []json.RawMessage{}
	}
	return json.Marshal(doc)
}

// CheckDocument says what is wrong with a text from the editor, and removes what only
// the server says in it.
func CheckDocument(doc *storageformat.Node, problems map[string]string) {
	if err := storageformat.Check(doc); err != nil {
		problems["document"] = "The document can't be stored: " + err.Error() + "."
	} else if len(storageformat.ToStorage(doc)) > maxStorage {
		problems["document"] = "A page can have at most 5 MB."
	}
	links.Clean(doc)
}

func (s *Service) getDocument(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	p, err := find(r.Context(), s.DB, u.ID, id, true, "")
	if err != nil {
		return err
	}
	var draft *time.Time
	if err := s.DB.QueryRow(r.Context(), "SELECT max(saved_at) FROM page_drafts WHERE page_id = $1 AND user_id = $2", id, u.ID).Scan(&draft); err != nil {
		return err
	}
	return s.answerDocument(w, r, u, p, draft)
}

func (s *Service) saveDocument(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadUpTo[struct {
		BasedOn  int
		Title    string
		Document *storageformat.Node
		Message  *string
	}](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	title, message := checkTitle(body.Title, problems), checkMessage(body.Message, problems)
	CheckDocument(body.Document, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if body.BasedOn != p.latest {
			return errOld
		}
		// What they were writing is published now.
		if _, err := tx.Exec(r.Context(), "DELETE FROM page_drafts WHERE page_id = $1 AND user_id = $2", p.id, u.ID); err != nil {
			return err
		}
		return publish(r.Context(), tx, p, title, body.Document, message, u.ID)
	})
	if err != nil {
		return err
	}
	return s.answerNewest(w, r, u, p.id)
}

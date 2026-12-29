package comments

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

// The operations for our own web app: whole threads, with documents, names, and
// what the person who asks may do.

func (s *Service) ownRoutes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/comments", accounts.Require(s.threads))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/comments", accounts.Require(s.write))
	mux.HandleFunc("GET "+auth.Path+"/comments/{id}/replies", accounts.Require(s.replies))
	mux.HandleFunc("PUT "+auth.Path+"/comments/{id}", accounts.Require(s.edit))
	mux.HandleFunc("PUT "+auth.Path+"/comments/{id}/resolution", accounts.Require(s.setResolution))
}

type rights struct {
	person             string
	comment, moderates bool
}

// rightsOn says what someone may do with the comments on a page.
func (s *Service) rightsOn(r *http.Request, u auth.User, page int64) (rights, error) {
	out := rights{person: strings.ReplaceAll(u.ID, "-", "")}
	var space int64
	var active, owner bool
	if err := s.DB.QueryRow(r.Context(), "SELECT space_id, status = 'current', owner_id = $2 FROM pages WHERE id = $1", page, u.ID).Scan(&space, &active, &owner); err != nil {
		return out, err
	}
	in, err := access.In(r.Context(), s.DB, u.ID, space)
	out.comment = active && in.Has(access.Comment)
	out.moderates = owner || in.Has(access.Administer)
	return out, err
}

// shown is a comment with its document as it is stored.
type shown struct {
	api.Comment
	Document json.RawMessage `json:"document"`
}

type thread struct {
	Comment     shown   `json:"comment"`
	Replies     []shown `json:"replies"`
	MoreReplies bool    `json:"moreReplies"`
}

func (s *Service) own(ctx context.Context, c comment, may rights) (shown, error) {
	document, err := pages.WithContent(ctx, s.DB, may.person, c.page, c.document)
	if err != nil {
		return shown{}, err
	}
	out := api.Comment{
		Id: text(c.id), PageId: text(c.page), ParentId: textOf(c.parent), ThreadId: text(c.id), Kind: api.CommentKind(kindOf(c.inline)),
		AuthorId: c.author, AuthorName: c.name, CreatedAt: c.created, ModifiedAt: c.modified, Version: c.version,
		CanEdit: may.comment && c.author == may.person, CanDelete: may.comment && (may.moderates || c.author == may.person && !c.replies),
	}
	if c.root != nil {
		out.ThreadId = text(*c.root)
	}
	if c.inline && c.root == nil {
		out.Selection, out.Marker, out.Anchored = &c.selection, &c.marker, &c.anchored
		resolved := c.resolution == "resolved"
		out.Resolved = &resolved
	}
	return shown{out, document}, nil
}

func (s *Service) threads(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	kind, state := q.OneOf("kind", kinds...), q.OneOf("state", "open", "resolved")
	only := q.IDs("comment", 1)
	limit, after := q.Int("limit", 25, 1, 100), q.Cursor("newest")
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
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	may, err := s.rightsOn(r, u, id)
	if err != nil {
		return err
	}
	found, err := several(r.Context(), s.DB, columns+from+` AND c.page_id = $2 AND c.root_id IS NULL AND ($3 = '' OR c.inline = ($3 = 'inline')) AND ($4 = '' OR (c.resolution = 'resolved') = ($4 = 'resolved'))
		AND ($5::bigint[] IS NULL OR c.id IN (SELECT coalesce(root_id, id) FROM comments WHERE id = ANY($5)))
		AND (NOT $6 OR (c.created_at, c.id) < ($7::timestamptz, $8::bigint)) ORDER BY c.created_at DESC, c.id DESC LIMIT $9`,
		u.ID, id, kind, state, only, after != nil, start.Value, start.ID, limit+1)
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	results := []thread{}
	if len(found) > limit {
		found = found[:limit]
		last := found[limit-1]
		next := q.Next(w, r, httpapi.Cursor{Sort: "newest", Value: last.created.Format(time.RFC3339Nano), ID: last.id})
		links.Next = &next
	}
	ids := make([]int64, len(found))
	for i, c := range found {
		ids[i] = c.id
	}
	replies, err := several(r.Context(), s.DB, columns+from+` AND c.id IN (SELECT id FROM unnest($2::bigint[]) t(root), LATERAL (SELECT id FROM comments WHERE root_id = t.root ORDER BY id LIMIT $3) f) ORDER BY c.id`,
		u.ID, ids, firstReplies+1)
	if err != nil {
		return err
	}
	of := map[int64][]shown{}
	for _, c := range replies {
		out, err := s.own(r.Context(), c, may)
		if err != nil {
			return err
		}
		of[*c.root] = append(of[*c.root], out)
	}
	for _, c := range found {
		first, err := s.own(r.Context(), c, may)
		if err != nil {
			return err
		}
		one := thread{Comment: first, Replies: of[c.id]}
		if one.Replies == nil {
			one.Replies = []shown{}
		}
		if len(one.Replies) > firstReplies {
			one.Replies, one.MoreReplies = one.Replies[:firstReplies], true
		}
		results = append(results, one)
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
	return nil
}

// replies has those after one of them, oldest first.
func (s *Service) replies(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 100, 1, 100), q.IDs("after", 1)
	if err := q.Err(); err != nil {
		return err
	}
	c, err := find(r.Context(), s.DB, u.ID, id, nil)
	if err != nil {
		return err
	}
	may, err := s.rightsOn(r, u, c.page)
	if err != nil {
		return err
	}
	since := int64(0)
	if len(after) > 0 {
		since = after[0]
	}
	found, err := several(r.Context(), s.DB, columns+from+" AND c.root_id = $2 AND c.id > $3 ORDER BY c.id LIMIT $4", u.ID, id, since, limit+1)
	if err != nil {
		return err
	}
	results := []shown{}
	for _, c := range found[:min(limit, len(found))] {
		out, err := s.own(r.Context(), c, may)
		if err != nil {
			return err
		}
		results = append(results, out)
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "more": len(found) > limit})
	return nil
}

func (s *Service) answerOwn(w http.ResponseWriter, r *http.Request, u auth.User, code int, id int64) error {
	c, err := find(r.Context(), s.DB, u.ID, id, nil)
	if err != nil {
		return err
	}
	may, err := s.rightsOn(r, u, c.page)
	if err != nil {
		return err
	}
	out, err := s.own(r.Context(), c, may)
	if err != nil {
		return err
	}
	httpapi.JSON(w, code, out)
	return nil
}

func (s *Service) write(w http.ResponseWriter, r *http.Request, u auth.User) error {
	page, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, err := httpapi.ReadUpTo[struct {
		Kind      string
		ParentID  *string
		Document  *storageformat.Node
		Selection *Selection
	}](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	checkDocument(body.Document, "document", problems)
	if !validKind(body.Kind) {
		problems["kind"] = "It is footer or inline."
	}
	n := written{page: page, inline: body.Kind == "inline", document: body.Document, selection: body.Selection}
	if body.ParentID != nil {
		id, ok := httpapi.ParseID(*body.ParentID)
		if !ok {
			problems["parentId"] = "It must be a number."
		}
		n.parent = &id
	} else if n.inline && (n.selection == nil || n.selection.Text == "" || strings.ContainsRune(n.selection.Text, 0)) {
		problems["selection"] = "Choose the text that the comment is about."
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	id, err := s.add(r.Context(), u.ID, n)
	if err != nil {
		return err
	}
	return s.answerOwn(w, r, u, http.StatusCreated, id)
}

func (s *Service) edit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadUpTo[struct {
		BasedOn  int
		Document *storageformat.Node
	}](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	checkDocument(body.Document, "document", problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	id, err := s.change(r, u, nil, func(tx pgx.Tx, c comment, _ bool) error {
		if body.BasedOn != c.version {
			return errOld
		}
		return rewrite(r.Context(), tx, u, c, body.Document, "")
	})
	if err != nil {
		return err
	}
	return s.answerOwn(w, r, u, http.StatusOK, id)
}

func (s *Service) setResolution(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadKnown[api.CommentResolution](w, r)
	if err != nil {
		return err
	}
	id, err := s.change(r, u, nil, func(tx pgx.Tx, c comment, _ bool) error {
		return resolve(r.Context(), tx, u, c, body.Resolved)
	})
	if err != nil {
		return err
	}
	return s.answerOwn(w, r, u, http.StatusOK, id)
}

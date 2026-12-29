package search

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/labels"
	"github.com/occupysaas/sophidora/internal/query"
)

// sorts are the columns behind the fields. a is empty for a page.
var sorts = map[query.Field]string{
	"created":      "coalesce(a.created_at, p.created_at)",
	"id":           "coalesce(a.id, p.id)",
	"lastmodified": "coalesce(a.modified_at, p.modified_at)",
	"space":        "lower(s.key)",
	"title":        "lower(coalesce(a.title, p.title))",
	"type":         "(a.id IS NOT NULL)",
}

// compiled is a query as conditions of PostgreSQL. What people write is only ever in args.
type compiled struct {
	args []any
	// wanted are the words to mark in what was found, and ranks finds any of them.
	wanted []string
	ranks  []string
	me     string
}

func (c *compiled) arg(value any) string {
	c.args = append(c.args, value)
	return fmt.Sprintf("$%d", len(c.args))
}

// where writes a condition. With not, it is inside an odd number of NOTs.
func (c *compiled) where(e *query.Expr, not bool) (string, error) {
	switch e.Op {
	case query.And, query.Or:
		left, err := c.where(e.Left, not)
		if err != nil {
			return "", err
		}
		right, err := c.where(e.Right, not)
		return "(" + left + " " + string(e.Op) + " " + right + ")", err
	case query.Not:
		right, err := c.where(e.Right, !not)
		return "(" + right + ") IS NOT TRUE", err
	case query.NotEqual, query.NotMatch, query.NotIn:
		positive := *e
		positive.Op = map[query.Operator]query.Operator{query.NotEqual: query.Equal, query.NotMatch: query.Match, query.NotIn: query.In}[e.Op]
		condition, err := c.where(&positive, !not)
		return "(" + condition + ") IS NOT TRUE", err
	case query.Match:
		return c.match(e, not)
	}
	var texts []string
	var ids []int64
	for _, v := range e.Values {
		text := v.Text
		if e.Field == "label" {
			name, ok := labels.Clean(text)
			if !ok {
				return "", v.Fail("this can't be a label")
			}
			text = name
		}
		texts, ids = append(texts, text), append(ids, v.ID)
	}
	switch e.Field {
	case "created", "lastmodified":
		v, column := e.Values[0], sorts[e.Field]
		switch e.Op {
		case query.Less:
			return column + " < " + c.arg(v.From), nil
		case query.LessEqual:
			return column + " < " + c.arg(v.To), nil
		case query.Greater:
			return column + " >= " + c.arg(v.To), nil
		case query.GreaterEqual:
			return column + " >= " + c.arg(v.From), nil
		}
		return "(" + column + " >= " + c.arg(v.From) + " AND " + column + " < " + c.arg(v.To) + ")", nil
	case "type":
		var kinds []string
		if slices.Contains(texts, "page") {
			kinds = append(kinds, "a.id IS NULL")
		}
		if slices.Contains(texts, "attachment") {
			kinds = append(kinds, "a.id IS NOT NULL")
		}
		if kinds == nil {
			return "false", nil
		}
		return "(" + strings.Join(kinds, " OR ") + ")", nil
	case "title":
		return "coalesce(a.title, p.title) = ANY(" + c.arg(texts) + "::text[])", nil
	case "space":
		return "p.space_id IN (SELECT id FROM spaces WHERE lower(key) IN (SELECT lower(k) FROM unnest(" + c.arg(texts) + "::text[]) k))", nil
	case "id":
		return "coalesce(a.id, p.id) = ANY(" + c.arg(ids) + "::bigint[])", nil
	case "creator":
		return "coalesce((SELECT author_id FROM attachment_versions WHERE attachment_id = a.id ORDER BY number LIMIT 1), p.author_id) = ANY(" + c.arg(texts) + "::uuid[])", nil
	case "contributor":
		people := c.arg(texts)
		return "CASE WHEN a.id IS NULL THEN EXISTS (SELECT FROM page_versions o WHERE o.page_id = p.id AND o.author_id = ANY(" + people + "::uuid[]))" +
			" ELSE EXISTS (SELECT FROM attachment_versions o WHERE o.attachment_id = a.id AND o.author_id = ANY(" + people + "::uuid[])) END", nil
	}
	// The rest is only about pages. A file never fits.
	condition := ""
	switch e.Field {
	case "label":
		condition = "EXISTS (SELECT FROM page_labels l WHERE l.page_id = p.id AND l.name = ANY(" + c.arg(texts) + "::text[]))"
	case "owner":
		condition = "p.owner_id = ANY(" + c.arg(texts) + "::uuid[])"
	case "parent":
		condition = "p.parent_id = ANY(" + c.arg(ids) + "::bigint[])"
	case "ancestor":
		// IS TRUE keeps PostgreSQL from making a join of it, which took half a minute with 20,000 pages.
		condition = `(p.id IN (WITH RECURSIVE down AS (SELECT id, space_id FROM pages WHERE id = ANY(` + c.arg(ids) + `::bigint[])
			UNION SELECT o.id, o.space_id FROM pages o JOIN down ON o.space_id = down.space_id AND o.parent_id = down.id)
			SELECT o.id FROM pages o JOIN down ON o.space_id = down.space_id AND o.parent_id = down.id)) IS TRUE`
	case "watcher":
		// Parse allows nobody else.
		condition = "EXISTS (SELECT FROM page_watches w WHERE w.page_id = p.id AND w.watching AND w.user_id = " + c.arg(c.me) + "::uuid)"
	default:
		return "", fmt.Errorf("no condition for the field %s", e.Field)
	}
	return "(a.id IS NULL AND " + condition + ")", nil
}

// match looks for words. A title has weight A for a page and B for a file.
func (c *compiled) match(e *query.Expr, not bool) (string, error) {
	weight := ""
	if e.Field == "title" {
		weight = "AB"
	}
	var parts []string
	for _, term := range e.Values[0].Terms {
		found := sequence(term.Text)
		if len(found) == 0 {
			continue
		}
		var phrase strings.Builder
		for i, w := range found {
			after := weight
			if i > 0 {
				fmt.Fprintf(&phrase, " <%d> ", w.gap)
			}
			// One character of a language without spaces is the beginning of a pair.
			if runes := []rune(w.text); term.Prefix && i == len(found)-1 || len(runes) == 1 && together(runes[0]) {
				after = "*" + weight
			}
			// Words are only letters, digits and marks, so nothing needs to be escaped.
			phrase.WriteString("'" + w.text + "'")
			if after != "" {
				phrase.WriteString(":" + after)
			}
			if !not {
				c.wanted = append(c.wanted, w.text)
			}
		}
		// What isn't separated by a space was one word for whoever wrote it.
		parts = append(parts, "("+phrase.String()+")")
	}
	if len(parts) == 0 {
		return "", e.Values[0].Fail("say which words to look for")
	}
	all := strings.Join(parts, " & ")
	if !not {
		c.ranks = append(c.ranks, strings.Join(parts, " | "))
	}
	return "e.words @@ " + c.arg(all) + "::text::tsquery", nil
}

func order(sort []query.Sort) string {
	var out []string
	for _, s := range sort {
		column := sorts[s.Field]
		if s.Desc {
			column += " DESC"
		}
		out = append(out, column)
	}
	return strings.Join(append(out, "e.id DESC"), ", ")
}

// asked is a query that is ready to run.
type asked struct {
	compiled
	where string // from FROM to the last condition
	sort  []query.Sort
}

func (s *Service) ask(u auth.User, text string, archived bool) (*asked, error) {
	parsed, err := query.Parse(text, u.ID, time.Now())
	a, condition := asked{compiled: compiled{args: []any{u.ID, archived}, me: u.ID}}, "true"
	if err == nil {
		a.sort = parsed.OrderBy
		if parsed.Where != nil {
			condition, err = a.compiled.where(parsed.Where, false)
		}
	}
	if wrong, ok := errors.AsType[*query.Error](err); ok {
		return nil, httpapi.Invalid(map[string]string{"cql": wrong.Error()})
	}
	a.where = tables + access.VisiblePage + " AND " + findable + "$2) AND (" + condition + ")"
	return &a, err
}

// order returns how good a result is, if scored, and what to sort by.
func (a *asked) order(scored bool) (score, sort string) {
	score = "0"
	if len(a.ranks) > 0 && (scored || len(a.sort) == 0) {
		score = "ts_rank(e.words, " + a.arg(strings.Join(a.ranks, " | ")) + "::text::tsquery, 1)"
	}
	switch {
	case len(a.sort) > 0:
		return score, order(a.sort)
	case len(a.ranks) > 0:
		return score, score + " DESC, e.id DESC"
	}
	return score, order([]query.Sort{{Field: "lastmodified", Desc: true}})
}

// byQuery answers a search in the query language. Its lists can have any order, so a
// cursor counts what came before.
func (s *Service) byQuery(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	text := q.Text("cql")
	for _, name := range []string{"query", "label", "spaceId", "authorId", "modifiedAfter", "modifiedBefore"} {
		if q.Has(name) {
			q.Wrong(name, "Say this in cql instead.")
		}
	}
	archived, limit, after := q.Bool("archived"), q.Int("limit", 25, 1, 100), q.Cursor("cql")
	offset := int64(0)
	if after != nil {
		if offset = after.ID; offset < 0 {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.ask(u, text, archived)
	if err != nil {
		return err
	}
	_, sort := a.order(false)
	rows, err := s.DB.Query(r.Context(), "SELECT "+columns+a.where+" ORDER BY "+sort+" LIMIT "+a.arg(limit+1)+" OFFSET "+a.arg(offset), a.args...)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]result{}, rows, func(row pgx.CollectableRow) (result, error) { return read(row, a.wanted) })
	if err != nil {
		return err
	}
	var next *string
	if len(results) > limit {
		results = results[:limit]
		address := q.Next(w, r, httpapi.Cursor{Sort: "cql", ID: offset + int64(limit)})
		next = &address
	}
	s.answer(w, r, results, next)
	return nil
}

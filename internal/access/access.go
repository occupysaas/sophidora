// Package access decides who may do what in a space, and keeps the groups. The
// rules themselves are functions in the database, spaces_allowing and hidden_pages, so that lists
// and single pages can't differ.
package access

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// Right is something that a person may do in a space.
type Right string

const (
	View       Right = "view"
	Create     Right = "create"
	Edit       Right = "edit"
	Delete     Right = "delete"
	Comment    Right = "comment"
	Administer Right = "administer"
)

var all = []Right{View, Create, Edit, Delete, Comment, Administer}

// ErrRefused is for someone who sees a space but may not do this in it.
var ErrRefused = httpapi.Fail(http.StatusForbidden, "You don't have the permission to do this in this space.")

// VisiblePage is the condition that the person $1 can see the page p. Everything
// that reads pages must use it.
const VisiblePage = " p.space_id IN (SELECT spaces_allowing($1, 'view')) AND p.id NOT IN (SELECT hidden_pages($1))"

// Rights is what someone may do in one space. It is empty for a space that they
// can't see, which must look like one that doesn't exist.
type Rights []Right

func (r Rights) Has(right Right) bool { return slices.Contains(r, right) }

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// In reads the rights of a person in a space.
func In(ctx context.Context, db querier, person string, space int64) (Rights, error) {
	rows, err := db.Query(ctx, "SELECT r FROM unnest($3::text[]) WITH ORDINALITY o(r, n) WHERE $2 IN (SELECT spaces_allowing($1, r)) ORDER BY n", person, space, all)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[Right])
}

// Require answers missing if a person can't see a space, and ErrRefused if they
// can but don't have the right.
func Require(ctx context.Context, db querier, person string, space int64, right Right, missing error) (Rights, error) {
	rights, err := In(ctx, db, person, space)
	switch {
	case err != nil:
		return nil, err
	case !rights.Has(View):
		return nil, missing
	case !rights.Has(right):
		return nil, ErrRefused
	}
	return rights, nil
}

// Open lets everyone who is signed in work in a new space.
func Open(ctx context.Context, tx pgx.Tx, space int64) error {
	_, err := tx.Exec(ctx, "INSERT INTO space_permissions (space_id, allows) VALUES ($1, $2)", space, []Right{View, Create, Edit, Delete, Comment})
	return err
}

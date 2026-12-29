package pages

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const maxEntries = 100

var errRestricted = httpapi.Fail(http.StatusForbidden, "Only some people may change this page.")

// mayEdit says whether the restriction of a page lets someone change it. They
// also need the right in the space.
func mayEdit(ctx context.Context, db querier, person string, page int64) (may bool, err error) {
	err = db.QueryRow(ctx, "SELECT p.restriction = 'none' OR page_admits($1, p, true) FROM pages p WHERE p.id = $2", person, page).Scan(&may)
	return may, err
}

func (s *Service) getRestrictions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	if _, err := find(r.Context(), s.DB, u.ID, id, false, ""); err != nil {
		return err
	}
	return s.answerRestrictions(w, r, id)
}

func (s *Service) answerRestrictions(w http.ResponseWriter, r *http.Request, id int64) error {
	var answer api.PageRestrictions
	if err := s.DB.QueryRow(r.Context(), "SELECT restriction FROM pages WHERE id = $1", id).Scan(&answer.Restriction); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT CASE WHEN r.user_id IS NULL THEN 'group' ELSE 'person' END,
		coalesce(replace(r.user_id::text, '-', ''), r.group_id::text), coalesce(u.name, g.name), r.can_edit
		FROM page_restrictions r LEFT JOIN users u ON u.id = r.user_id LEFT JOIN groups g ON g.id = r.group_id WHERE r.page_id = $1 ORDER BY r.id`, id)
	if err != nil {
		return err
	}
	answer.Entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (e api.PageRestriction, err error) {
		return e, row.Scan(&e.Kind, &e.Id, &e.Name, &e.CanEdit)
	})
	if err != nil {
		return err
	}
	// Whoever sees a page sees all pages above it.
	rows, err = s.DB.Query(r.Context(), `WITH RECURSIVE up AS (
			SELECT id, parent_id, title, restriction, 0 AS n FROM pages WHERE id = $1
			UNION ALL SELECT p.id, p.parent_id, p.title, p.restriction, n + 1 FROM pages p JOIN up ON p.id = up.parent_id)
		SELECT id, title FROM up WHERE n > 0 AND restriction = 'view' ORDER BY n DESC`, id)
	if err != nil {
		return err
	}
	answer.HiddenBy, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.PageName, err error) {
		var id int64
		err = row.Scan(&id, &p.Title)
		p.Id = text(id)
		return p, err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// setRestrictions replaces the restriction of a page. Whoever may edit the page may do it.
func (s *Service) setRestrictions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.PageRestrictionsUpdate](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	switch body.Restriction {
	case "none":
		if len(body.Entries) > 0 {
			problems["entries"] = "Leave them out for a page without a restriction."
		}
	case "edit", "view":
	default:
		problems["restriction"] = "It must be none, edit or view."
	}
	if len(body.Entries) > maxEntries {
		problems["entries"] = "There can be at most 100. Use a group."
	}
	for _, e := range body.Entries {
		if e.Kind != "person" && e.Kind != "group" {
			problems["entries"] = "Each must be a person or a group."
		}
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	p, err := s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if p.status == "trashed" {
			return errTrashed
		}
		if _, err := tx.Exec(r.Context(), "UPDATE pages SET restriction = $2 WHERE id = $1", p.id, string(body.Restriction)); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM page_restrictions WHERE page_id = $1", p.id); err != nil {
			return err
		}
		for _, e := range body.Entries {
			// An inactive person can stay in the list.
			done, err := tx.Exec(r.Context(), `INSERT INTO page_restrictions (page_id, user_id, group_id, can_edit)
				SELECT $1, u.id, g.id, $4 FROM (SELECT) one
				LEFT JOIN users u ON $2 = 'person' AND replace(u.id::text, '-', '') = $3 LEFT JOIN groups g ON $2 = 'group' AND g.id::text = $3
				WHERE u.id IS NOT NULL OR g.id IS NOT NULL
				ON CONFLICT (page_id, user_id, group_id) DO UPDATE SET can_edit = page_restrictions.can_edit OR excluded.can_edit`,
				p.id, string(e.Kind), e.Id, e.CanEdit || body.Restriction == "edit")
			if err != nil {
				return err
			}
			if done.RowsAffected() == 0 {
				return httpapi.Invalid(map[string]string{"entries": "Choose people and groups that exist."})
			}
		}
		may, err := mayEdit(r.Context(), tx, u.ID, p.id)
		if err == nil && !may {
			err = httpapi.Invalid(map[string]string{"entries": "You couldn't change the page any more. Add yourself, with the permission to edit."})
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.answerRestrictions(w, r, p.id)
}

// keepHidden makes sure that a page that goes to the trash doesn't open what is
// below it, which moves up. For pages in use someone has to decide. Those that
// are in the trash already are then only for their owner and administrators.
func keepHidden(ctx context.Context, tx pgx.Tx, p *page) error {
	var restriction string
	var used bool
	err := tx.QueryRow(ctx, `SELECT restriction, EXISTS (SELECT FROM pages c WHERE c.space_id = p.space_id AND c.parent_id = p.id AND c.status <> 'trashed')
		FROM pages p WHERE id = $1`, p.id).Scan(&restriction, &used)
	if err != nil || restriction != "view" {
		return err
	}
	if used {
		return httpapi.Fail(http.StatusBadRequest, "Only some people may see this page and the pages below it. Move those first, or remove the restriction.")
	}
	_, err = tx.Exec(ctx, `WITH below AS (UPDATE pages SET restriction = 'view' WHERE space_id = $1 AND parent_id = $2 RETURNING id)
		DELETE FROM page_restrictions WHERE page_id IN (SELECT id FROM below)`, p.space, p.id)
	return err
}

package notifications

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/mail"
)

// Service answers the operations on notifications and on who watches what.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
	// Email says whether email is set up.
	Email bool
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/notifications", accounts.Require(s.list))
	mux.HandleFunc("GET "+auth.Path+"/notifications/count", accounts.Require(s.count))
	mux.HandleFunc("POST "+auth.Path+"/notifications/read", accounts.Require(s.read))
	mux.HandleFunc("GET "+auth.Path+"/notification-settings", accounts.Require(s.settings))
	mux.HandleFunc("PUT "+auth.Path+"/notification-settings", accounts.Require(s.change))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/watch", accounts.Require(s.watching(pages)))
	mux.HandleFunc("PUT "+auth.Path+"/pages/{id}/watch", accounts.Require(s.watch(pages)))
	mux.HandleFunc("GET "+auth.Path+"/spaces/{id}/watch", accounts.Require(s.watching(spaces)))
	mux.HandleFunc("PUT "+auth.Path+"/spaces/{id}/watch", accounts.Require(s.watch(spaces)))
	// Mail programs send this to the address of the page that asks people.
	mux.HandleFunc("POST /email/stop/{token}", httpapi.Handle(s.stop))
}

// visible are the notifications n of $1 about pages p that they can still see.
const visible = " n.recipient_id = $1 AND p.status = 'current' AND" + access.VisiblePage

type item struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	PageID    string    `json:"pageId"`
	Title     string    `json:"title"`
	SpaceName string    `json:"spaceName"`
	CommentID *string   `json:"commentId,omitempty"`
	ActorName string    `json:"actorName"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	unread, limit, after := q.Bool("unread"), q.Int("limit", 25, 1, 100), q.Cursor("newest")
	if err := q.Err(); err != nil {
		return err
	}
	var before int64
	if after != nil {
		before = after.ID
	}
	rows, err := s.DB.Query(r.Context(), `SELECT n.id::text, n.kind, p.id::text, p.title, s.name, n.comment_id::text, a.name, n.created_at, n.read_at IS NOT NULL
		FROM notifications n JOIN pages p ON p.id = n.page_id JOIN spaces s ON s.id = p.space_id JOIN users a ON a.id = n.actor_id
		WHERE`+visible+` AND (NOT $2 OR n.read_at IS NULL) AND (NOT $3 OR n.id < $4) ORDER BY n.id DESC LIMIT $5`, u.ID, unread, after != nil, before, limit+1)
	if err != nil {
		return err
	}
	results, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	if len(results) > limit {
		results = results[:limit]
		last, _ := httpapi.ParseID(results[limit-1].ID)
		next := q.Next(w, r, httpapi.Cursor{Sort: "newest", ID: last})
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
	return nil
}

// mostCounted is enough for a number beside a bell.
const mostCounted = 100

func (s *Service) count(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var n int
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*) FROM (SELECT FROM notifications n JOIN pages p ON p.id = n.page_id WHERE n.read_at IS NULL AND"+visible+" LIMIT "+strconv.Itoa(mostCounted)+") c", u.ID).Scan(&n); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]int{"unread": n})
	return nil
}

func (s *Service) read(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		PageID  *string `json:"pageId"`
		Through *string `json:"through"`
	}](w, r)
	if err != nil {
		return err
	}
	// One of the two says which ones.
	column, value := "page_id =", body.PageID
	if value == nil {
		column, value = "id <=", body.Through
	}
	if value == nil || body.PageID != nil && body.Through != nil {
		return httpapi.Invalid(map[string]string{"pageId": "Send either this or through."})
	}
	id, ok := httpapi.ParseID(*value)
	if !ok {
		return httpapi.Invalid(map[string]string{"pageId": "It must be a number."})
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE notifications SET read_at = now(), email_at = NULL WHERE recipient_id = $1 AND read_at IS NULL AND "+column+" $2", u.ID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type settings struct {
	Email     bool    `json:"email"`
	Language  *string `json:"language"`
	Available bool    `json:"available"`
}

func (s *Service) settings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	out := settings{Available: s.Email}
	if err := s.DB.QueryRow(r.Context(), "SELECT email_notifications, language FROM users WHERE id = $1", u.ID).Scan(&out.Email, &out.Language); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) change(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		Email    *bool   `json:"email"`
		Language *string `json:"language"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.Language != nil && !mail.Known(*body.Language) {
		return httpapi.Invalid(map[string]string{"language": "Send a language such as en or pt-BR."})
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE users SET email_notifications = coalesce($2, email_notifications), language = coalesce($3, language) WHERE id = $1", u.ID, body.Email, body.Language); err != nil {
		return err
	}
	return s.settings(w, r, u)
}

func (s *Service) stop(w http.ResponseWriter, r *http.Request) error {
	tag, err := s.DB.Exec(r.Context(), "UPDATE users SET email_notifications = false WHERE email_stop = $1", r.PathValue("token"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpapi.Fail(http.StatusNotFound, "This link doesn't work.")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// watched is something to watch. Its SQL has the person as $1 and it as $2.
type watched struct {
	missing          error
	there, get, with string
	without          string
}

var pages = watched{
	missing: httpapi.Fail(http.StatusNotFound, "The page was not found."),
	there:   "SELECT EXISTS (SELECT FROM pages p WHERE p.id = $2 AND" + access.VisiblePage + ")",
	get: `SELECT coalesce((SELECT watching FROM page_watches WHERE user_id = $1 AND page_id = $2),
		EXISTS (SELECT FROM space_watches w JOIN pages p ON p.space_id = w.space_id WHERE w.user_id = $1 AND p.id = $2))`,
	with:    "INSERT INTO page_watches (user_id, page_id, watching) VALUES ($1, $2, true) ON CONFLICT (page_id, user_id) DO UPDATE SET watching = true",
	without: "INSERT INTO page_watches (user_id, page_id, watching) VALUES ($1, $2, false) ON CONFLICT (page_id, user_id) DO UPDATE SET watching = false",
}

var spaces = watched{
	missing: httpapi.Fail(http.StatusNotFound, "The space was not found."),
	there:   "SELECT $2::bigint IN (SELECT spaces_allowing($1, 'view'))",
	get:     "SELECT EXISTS (SELECT FROM space_watches WHERE user_id = $1 AND space_id = $2)",
	with:    "INSERT INTO space_watches (user_id, space_id) VALUES ($1, $2) ON CONFLICT DO NOTHING",
	without: "DELETE FROM space_watches WHERE user_id = $1 AND space_id = $2",
}

func (s *Service) check(ctx context.Context, what watched, person string, r *http.Request) (int64, error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return 0, err
	}
	var there bool
	if err := s.DB.QueryRow(ctx, what.there, person, id).Scan(&there); err != nil {
		return 0, err
	}
	if !there {
		return 0, what.missing
	}
	return id, nil
}

func (s *Service) watching(what watched) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := s.check(r.Context(), what, u.ID, r)
		if err != nil {
			return err
		}
		return s.answer(w, r, what, u, id)
	}
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, what watched, u auth.User, id int64) error {
	var watching bool
	if err := s.DB.QueryRow(r.Context(), what.get, u.ID, id).Scan(&watching); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]bool{"watching": watching})
	return nil
}

func (s *Service) watch(what watched) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		body, err := httpapi.Read[struct {
			Watching *bool `json:"watching"`
		}](w, r)
		if err != nil {
			return err
		}
		if body.Watching == nil {
			return httpapi.Invalid(map[string]string{"watching": "Send true or false."})
		}
		id, err := s.check(r.Context(), what, u.ID, r)
		if err != nil {
			return err
		}
		sql := what.without
		if *body.Watching {
			sql = what.with
		}
		if _, err := s.DB.Exec(r.Context(), sql, u.ID, id); err != nil {
			return err
		}
		return s.answer(w, r, what, u, id)
	}
}

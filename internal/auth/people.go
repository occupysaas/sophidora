package auth

import (
	"net/http"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// PeopleRoutes adds the operations that look people up.
func (s *Service) PeopleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /wiki/api/v2/users-bulk", s.Require(s.getAccounts))
	mux.HandleFunc("GET /wiki/rest/api/user/current", s.Require(s.current))
	mux.HandleFunc("GET "+Path+"/people", s.Require(s.findPeople))
}

// getAccounts also finds people who have left, because pages still name them.
// Ids that nobody has are left out.
func (s *Service) getAccounts(w http.ResponseWriter, r *http.Request, u User) error {
	body, err := httpapi.ReadKnown[api.AccountIds](w, r)
	if err != nil {
		return err
	}
	if len(body.AccountIds) == 0 || len(body.AccountIds) > 250 {
		return httpapi.Invalid(map[string]string{"accountIds": "Send 1 to 250 ids."})
	}
	// Only administrators see the email addresses of others.
	rows, err := s.DB.Query(r.Context(), `SELECT replace(id::text, '-', ''), name, CASE WHEN ($2 OR id = $3) AND email IS NOT NULL THEN email ELSE '' END,
		CASE WHEN active THEN 'active' ELSE 'inactive' END
		FROM users WHERE replace(id::text, '-', '') = ANY($1) ORDER BY id`, body.AccountIds, u.Administrator, u.ID)
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.Accounts{UnderscoreLinks: api.ListLinks{Base: &base}}
	answer.Results, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Account, error) {
		a := api.Account{AccountType: "atlassian"}
		err := row.Scan(&a.AccountId, &a.DisplayName, &a.Email, &a.AccountStatus)
		a.PublicName = a.DisplayName
		return a, err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// current is the person who asks, for programs that want to know whose token it is.
func (s *Service) current(w http.ResponseWriter, r *http.Request, u User) error {
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	base := s.Origin(r)
	httpapi.JSON(w, http.StatusOK, api.RestUser{Type: "known", AccountId: u.ID, AccountType: "atlassian", Email: u.Email, PublicName: u.Name, DisplayName: u.Name, UnderscoreLinks: api.RestLinks{Base: &base}})
	return nil
}

func (s *Service) findPeople(w http.ResponseWriter, r *http.Request, _ User) error {
	q := httpapi.ReadQuery(r)
	text, limit := q.Text("query"), q.Int("limit", 25, 1, 100)
	if err := q.Err(); err != nil {
		return err
	}
	if utf8.RuneCountInString(text) > 200 {
		return httpapi.Invalid(map[string]string{"query": "It can have at most 200 characters."})
	}
	rows, err := s.DB.Query(r.Context(), `SELECT replace(id::text, '-', ''), name FROM users
		WHERE active AND strpos(lower(name), lower($1)) > 0 ORDER BY lower(name), id LIMIT $2`, text, limit)
	if err != nil {
		return err
	}
	people, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.Person, err error) {
		return p, row.Scan(&p.Id, &p.Name)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.People{Results: people})
	return nil
}

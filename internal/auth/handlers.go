package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// Path is where the operations of Sophidora's own API start.
const Path = "/api/sophidora/1"

// Routes adds the sign-in and token operations.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+Path+"/session", httpapi.Handle(s.getSession))
	mux.HandleFunc("POST "+Path+"/session", httpapi.Handle(s.signIn))
	mux.HandleFunc("DELETE "+Path+"/session", httpapi.Handle(s.signOut))
	mux.HandleFunc("GET "+Path+"/tokens", s.RequireSession(s.listTokens))
	mux.HandleFunc("POST "+Path+"/tokens", s.RequireSession(s.createToken))
	mux.HandleFunc("DELETE "+Path+"/tokens/{id}", s.RequireSession(s.deleteToken))
}

type session struct {
	// User is nil if nobody is signed in.
	User      *User `json:"user"`
	FileLimit int64 `json:"fileLimit"`
}

func (s *Service) getSession(w http.ResponseWriter, r *http.Request) error {
	user, ok, err := s.user(r)
	if err != nil {
		return err
	}
	if !ok && r.Header.Get("Authorization") != "" {
		return s.wrongSecret(w, r, errSignIn)
	}
	if !ok {
		httpapi.JSON(w, http.StatusOK, session{FileLimit: s.FileLimit})
		return nil
	}
	httpapi.JSON(w, http.StatusOK, session{&user, s.FileLimit})
	return nil
}

func (s *Service) signIn(w http.ResponseWriter, r *http.Request) error {
	details, err := httpapi.Read[struct{ Email, Password string }](w, r)
	if err != nil {
		return err
	}
	email := strings.TrimSpace(details.Email)
	attempt, err := s.try(w, r, email)
	if err != nil {
		return err
	}
	user, found, err := s.one(r.Context(), "SELECT "+columns+" FROM users u WHERE u.email = lower($1) AND u.active", email)
	if err != nil {
		return err
	}
	hash := ""
	if found {
		if err := s.DB.QueryRow(r.Context(), "SELECT password_hash FROM users WHERE id = $1", user.ID).Scan(&hash); err != nil {
			return err
		}
	}
	// Do the same work for an unknown address and for an account without a password.
	if hash == "" {
		hash, found = noPassword, false
	}
	if len(details.Password) > 4*maxPassword || !passwordMatches(details.Password, hash) || !found {
		return httpapi.Fail(http.StatusUnauthorized, "The email address or password is wrong.")
	}
	if err := attempt.right(r.Context()); err != nil {
		return err
	}
	err = s.startSession(w, r, "", func(tx pgx.Tx) (string, error) {
		// Check the hash again under a lock, in case the password changed meanwhile.
		var id string
		err := tx.QueryRow(r.Context(), "SELECT id::text FROM users WHERE id = $1 AND active AND password_hash = $2 FOR SHARE", user.ID, hash).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errSignIn
		}
		return id, err
	})
	if err != nil {
		return err
	}
	if err := s.remember(w, r, user.ID); err != nil {
		slog.Error("remember browser", "error", err)
	}
	httpapi.JSON(w, http.StatusOK, session{&user, s.FileLimit})
	return nil
}

// startSession signs in the account that identify finds and locks. issuer is
// empty after signing in with a password.
func (s *Service) startSession(w http.ResponseWriter, r *http.Request, issuer string, identify func(pgx.Tx) (string, error)) error {
	ctx := r.Context()
	secret := newSecret()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := identify(tx)
		if err != nil {
			return err
		}
		batch := &pgx.Batch{}
		batch.Queue("DELETE FROM sessions WHERE expires_at < now()")
		if old, err := r.Cookie(cookieName); err == nil {
			batch.Queue("DELETE FROM sessions WHERE token_hash = $1", hashSecret(old.Value))
		}
		batch.Queue("INSERT INTO sessions (token_hash, user_id, expires_at, issuer) VALUES ($1, $2, $3, nullif($4, ''))",
			hashSecret(secret), id, time.Now().Add(sessionLife), issuer)
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, cookieName, secret, int(sessionLife.Seconds())))
	return nil
}

func (s *Service) signOut(w http.ResponseWriter, r *http.Request) error {
	var issuer string
	if cookie, err := r.Cookie(cookieName); err == nil {
		err := s.DB.QueryRow(r.Context(), "DELETE FROM sessions WHERE token_hash = $1 RETURNING coalesce(issuer, '')", hashSecret(cookie.Value)).Scan(&issuer)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	http.SetCookie(w, s.cookie(r, cookieName, "", -1))
	httpapi.JSON(w, http.StatusOK, map[string]string{"url": s.provider.signOutAddress(w, issuer)})
	return nil
}

func (s *Service) cookie(r *http.Request, name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.Origin(r), "https://"),
	}
}

type token struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"lastUsed"`
	// Token is only there in the answer that creates it.
	Token string `json:"token,omitempty"`
}

func (s *Service) listTokens(w http.ResponseWriter, r *http.Request, u User) error {
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, name, created_at, last_used_at FROM api_tokens WHERE user_id = $1 ORDER BY id DESC", u.ID)
	if err != nil {
		return err
	}
	tokens, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t token, err error) {
		return t, row.Scan(&t.ID, &t.Name, &t.Created, &t.LastUsed)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"tokens": tokens})
	return nil
}

func (s *Service) createToken(w http.ResponseWriter, r *http.Request, u User) error {
	details, err := httpapi.Read[struct{ Name string }](w, r)
	if err != nil {
		return err
	}
	t := token{Name: strings.TrimSpace(details.Name), Token: tokenPrefix + newSecret()}
	if t.Name == "" || utf8.RuneCountInString(t.Name) > 100 {
		return httpapi.Invalid(map[string]string{"name": "Enter a name of up to 100 characters."})
	}
	err = s.DB.QueryRow(r.Context(), "INSERT INTO api_tokens (user_id, name, token_hash) VALUES ($1, $2, $3) RETURNING id::text, created_at",
		u.ID, t.Name, hashSecret(t.Token)).Scan(&t.ID, &t.Created)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, t)
	return nil
}

func (s *Service) deleteToken(w http.ResponseWriter, r *http.Request, u User) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		id = 0 // no token has it
	}
	done, err := s.DB.Exec(r.Context(), "DELETE FROM api_tokens WHERE id = $1 AND user_id = $2", id, u.ID)
	if err != nil {
		return err
	}
	if done.RowsAffected() == 0 {
		return httpapi.Fail(http.StatusNotFound, "The API token was not found.")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

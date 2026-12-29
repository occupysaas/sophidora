// Package auth knows who is making a request: people signed in through the web
// app, and programs with an API token.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	netmail "net/mail"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const (
	cookieName  = "sophidora_session"
	sessionLife = 30 * 24 * time.Hour
	tokenPrefix = "sophidora_"

	minPassword = 12
	maxPassword = 128
)

// User is a person with an account.
type User struct {
	ID            string `json:"id"` // 32 hexadecimal digits
	Email         string `json:"email"`
	Name          string `json:"name"`
	Administrator bool   `json:"administrator"`
}

// Service signs people in and checks requests.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
	// Proxies are the networks of proxies that say where a request comes from.
	Proxies []netip.Prefix
	// FileLimit is the largest file on a page in bytes. The session has it, so that
	// the web app can refuse a larger one before it is sent.
	FileLimit int64
	// provider is nil without single sign-on. OIDCRoutes sets it.
	provider *provider
}

var errSignIn = httpapi.Fail(http.StatusUnauthorized, "Sign in, or send an API token that works.")

// Require passes the signed-in user to h, and answers 401 if there is none.
func (s *Service) Require(h func(http.ResponseWriter, *http.Request, User) error) http.HandlerFunc {
	return httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		user, ok, err := s.user(r)
		if err != nil {
			return err
		}
		if !ok {
			if r.Header.Get("Authorization") != "" {
				return s.wrongSecret(w, r, errSignIn)
			}
			return errSignIn
		}
		return h(w, r, user)
	})
}

// RequireSession is Require for what belongs to a browser. It refuses API
// tokens, so a leaked token can't make more tokens.
func (s *Service) RequireSession(h func(http.ResponseWriter, *http.Request, User) error) http.HandlerFunc {
	return s.Require(func(w http.ResponseWriter, r *http.Request, u User) error {
		if r.Header.Get("Authorization") != "" {
			return httpapi.Fail(http.StatusForbidden, "Sign in through the web app to do this.")
		}
		return h(w, r, u)
	})
}

// user finds who sent r. A request with an Authorization header never falls
// back to the session, so a program with a bad token finds out.
func (s *Service) user(r *http.Request) (User, bool, error) {
	if r.Header.Get("Authorization") != "" {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if strings.EqualFold(scheme, "Bearer") && strings.HasPrefix(token, tokenPrefix) {
			return s.userByToken(r.Context(), "", token)
		}
		email, token, ok := r.BasicAuth()
		if !ok || email == "" {
			return User{}, false, nil
		}
		return s.userByToken(r.Context(), email, token)
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return User{}, false, nil
	}
	return s.one(r.Context(), `SELECT `+columns+` FROM users u JOIN sessions s ON s.user_id = u.id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active`, hashSecret(cookie.Value))
}

func (s *Service) userByToken(ctx context.Context, email, token string) (User, bool, error) {
	hash := hashSecret(token)
	user, ok, err := s.one(ctx, `SELECT `+columns+` FROM users u JOIN api_tokens t ON t.user_id = u.id
		WHERE t.token_hash = $1 AND ($2 = '' OR u.email = lower($2)) AND u.active`, hash, email)
	if err != nil || !ok {
		return user, ok, err
	}
	// Once a minute is exact enough, and saves a write on most requests.
	_, err = s.DB.Exec(ctx, `UPDATE api_tokens SET last_used_at = now()
		WHERE token_hash = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, hash)
	return user, true, err
}

// columns are the columns of users, as u, that one reads.
const columns = "replace(u.id::text, '-', ''), u.email, u.name, u.administrator"

func (s *Service) one(ctx context.Context, sql string, args ...any) (User, bool, error) {
	var u User
	err := s.DB.QueryRow(ctx, sql, args...).Scan(&u.ID, &u.Email, &u.Name, &u.Administrator)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	return u, err == nil, err
}

// AddUser creates an account and returns its ID. Without a password, the
// person can only use single sign-on.
func AddUser(ctx context.Context, db *pgxpool.Pool, u User, password string) (string, error) {
	if a, err := netmail.ParseAddress(u.Email); err != nil || a.Address != u.Email {
		return "", errors.New("the email address is not valid")
	}
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return "", errors.New("the name is empty")
	}
	hash := ""
	if password != "" {
		if err := checkPassword(password); err != nil {
			return "", err
		}
		hash = hashPassword(password)
	}
	var id string
	err := db.QueryRow(ctx, `INSERT INTO users (email, name, password_hash, administrator)
		VALUES (lower($1), $2, $3, $4) RETURNING replace(id::text, '-', '')`, u.Email, u.Name, hash, u.Administrator).Scan(&id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "users_email_key" {
		return "", errors.New("another account uses this email address")
	}
	return id, err
}

// ActiveAccount finds the id of someone who can sign in.
func ActiveAccount(ctx context.Context, db *pgxpool.Pool, email string) (id string, err error) {
	err = db.QueryRow(ctx, "SELECT id::text FROM users WHERE email = lower($1) AND active", email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = fmt.Errorf("no active account has the email address %q", email)
	}
	return id, err
}

// SetPassword replaces an account's password, and ends its sessions. Its API tokens
// only stop working with revoke. Otherwise it says how many there are.
func SetPassword(ctx context.Context, db *pgxpool.Pool, email, password string, revoke bool) (tokens int, err error) {
	if err := checkPassword(password); err != nil {
		return 0, err
	}
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, "UPDATE users SET password_hash = $2 WHERE email = lower($1) RETURNING id::text", email, hashPassword(password)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("no account has this email address")
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", id); err != nil {
			return err
		}
		if revoke {
			_, err = tx.Exec(ctx, "DELETE FROM api_tokens WHERE user_id = $1", id)
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM api_tokens WHERE user_id = $1", id).Scan(&tokens)
	})
	return tokens, err
}

// SetActive says whether someone can sign in. For someone who can't any more,
// sessions and API tokens end for good. What they wrote stays.
func SetActive(ctx context.Context, db *pgxpool.Pool, email string, active bool) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// One change at a time, so that two can't take away the last administrators.
		if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, "UPDATE users SET active = $2 WHERE email = lower($1) RETURNING id::text", email, active).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("no account has this email address")
		}
		if err != nil || active {
			return err
		}
		var administrated bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM users WHERE administrator AND active)").Scan(&administrated); err != nil {
			return err
		}
		if !administrated {
			return errors.New("this is the last active administrator. Add another one first")
		}
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM gidora_tokens WHERE user_id = $1", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM gidora_oauth_states WHERE user_id = $1", id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM api_tokens WHERE user_id = $1", id)
		return err
	})
}

func checkPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return errors.New("the password must have at least 12 and at most 128 characters")
	}
	return nil
}

// Secrets have 130 random bits or more, so a fast hash is enough for them.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func newSecret() string { return rand.Text() + rand.Text() }

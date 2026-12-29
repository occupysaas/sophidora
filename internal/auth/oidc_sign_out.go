package auth

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	signedOutPath   = oidcPath + "/signed-out"
	signedOutCookie = "sophidora_signed_out"
	signOutPatience = 2 * time.Second
)

// signOutAddress is where a browser goes on to after its session here has ended,
// to sign out at the provider if the session began there (RP-Initiated Logout 1.0).
// It is empty if there is nothing to do there. Without an ID token, which isn't
// kept, the provider asks the person first.
func (p *provider) signOutAddress(w http.ResponseWriter, issuer string) string {
	if p == nil || !p.SignOut || p.Issuer != issuer {
		return ""
	}
	// Nobody waits long to sign out because the provider is down.
	found := make(chan *endpoints, 1)
	go func() {
		about, _ := p.discover(oidc.ClientContext(context.Background(), providerHTTP))
		found <- about
	}()
	var about *endpoints
	select {
	case about = <-found:
	case <-time.After(signOutPatience):
	}
	if about == nil || about.endSession == "" {
		slog.Warn("Signed out of Sophidora only: the provider can't be reached or has no end_session_endpoint with HTTPS")
		return ""
	}
	address, err := url.Parse(about.endSession)
	if err != nil {
		return ""
	}
	state := newSecret()
	p.setSignedOutCookie(w, state, int(attemptLife.Seconds()))
	q := address.Query()
	q.Set("client_id", p.ClientID)
	q.Set("post_logout_redirect_uri", p.origin+signedOutPath)
	q.Set("state", state)
	address.RawQuery = q.Encode()
	return address.String()
}

// signedOut is where providers send people back to. It ends nothing, and only
// says so if this browser did sign out.
func (p *provider) signedOut(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	p.setSignedOutCookie(w, "", -1)
	page := "/sign-in"
	state := r.URL.Query()["state"]
	if cookie, err := r.Cookie(signedOutCookie); err == nil && len(state) == 1 && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state[0])) == 1 {
		page += "?signed-out"
	}
	http.Redirect(w, r, page, http.StatusFound)
	return nil
}

func (p *provider) setSignedOutCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: signedOutCookie, Value: value, Path: signedOutPath, MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(p.origin, "https://"),
	})
}

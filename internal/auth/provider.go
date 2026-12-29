package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

func secureEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

type provider struct {
	OIDCConfig
	origin, redirect string
	mu               sync.Mutex
	found            *endpoints
}

// endpoints is what the provider says about itself.
type endpoints struct {
	client   oauth2.Config
	verifier *oidc.IDTokenVerifier
	// sendsIssuer promises the parameter iss in every callback (RFC 9207).
	sendsIssuer bool
	// endSession is empty if the provider has none that can be used.
	endSession string
}

// Bound key refreshes too, which can outlive the request that started them.
// A redirect must never forward a code or client secret to another endpoint.
var providerHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (p *provider) discover(ctx context.Context) (*endpoints, error) {
	// Time spent waiting for another discovery counts against this attempt.
	ctx, cancel := context.WithTimeout(ctx, providerHTTP.Timeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.found != nil {
		return p.found, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	about, err := oidc.NewProvider(ctx, p.Issuer)
	if err != nil {
		return nil, err
	}
	endpoint := about.Endpoint()
	var metadata struct {
		Keys        string   `json:"jwks_uri"`
		Algorithms  []string `json:"id_token_signing_alg_values_supported"`
		SendsIssuer any      `json:"authorization_response_iss_parameter_supported"`
		EndSession  any      `json:"end_session_endpoint"`
	}
	if about.Claims(&metadata) != nil || !secureEndpoint(endpoint.AuthURL) || !secureEndpoint(endpoint.TokenURL) || !secureEndpoint(metadata.Keys) {
		return nil, errors.New("invalid provider endpoints")
	}
	var algorithms []string
	for _, alg := range metadata.Algorithms {
		switch alg {
		case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA":
			algorithms = append(algorithms, alg)
		}
	}
	if len(metadata.Algorithms) == 0 {
		algorithms = []string{"RS256"}
	}
	if len(algorithms) == 0 {
		return nil, errors.New("no supported signature algorithm")
	}
	if p.ClientSecret == "" {
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	p.found = &endpoints{
		client: oauth2.Config{
			ClientID: p.ClientID, ClientSecret: p.ClientSecret,
			Endpoint: endpoint, RedirectURL: p.redirect,
			Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier:    about.VerifierContext(oidc.ClientContext(context.Background(), providerHTTP), &oidc.Config{ClientID: p.ClientID, SupportedSigningAlgs: algorithms}),
		sendsIssuer: metadata.SendsIssuer == true,
	}
	// Signing in works without it.
	if address, _ := metadata.EndSession.(string); secureEndpoint(address) {
		p.found.endSession = address
	}
	return p.found, nil
}

type identity struct {
	issuer, subject, email string
	verified               bool
}

func (p *endpoints) verify(ctx context.Context, raw, issuer, nonce string) (*identity, error) {
	token, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	// Verify checks signature, audience, expiry and issuer (with a Google alias).
	// Require the exact configured issuer and check nonce and authorized party here.
	var claims map[string]any
	if token.Claims(&claims) != nil || token.Issuer != issuer || token.Subject == "" || token.Nonce != nonce || !token.Expiry.After(time.Now()) {
		return nil, errors.New("invalid ID token claims")
	}
	if azp, present := claims["azp"]; (present || len(token.Audience) > 1) && azp != p.client.ClientID {
		return nil, errors.New("wrong authorized party")
	}
	email, _ := claims["email"].(string)
	return &identity{issuer: issuer, subject: token.Subject, email: email, verified: claims["email_verified"] == true}, nil
}

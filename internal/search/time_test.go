package search

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

func TestSearchesEnd(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	err := inTime(1, func(_ http.ResponseWriter, r *http.Request, _ auth.User) error {
		<-r.Context().Done()
		return r.Context().Err()
	})(nil, r, auth.User{})
	var known *httpapi.Error
	if !errors.As(err, &known) || known.Status != http.StatusServiceUnavailable {
		t.Errorf("a search without an end = %v, want 503", err)
	}
	wrong := errors.New("something else")
	if err := inTime(patience, func(http.ResponseWriter, *http.Request, auth.User) error { return wrong })(nil, r, auth.User{}); err != wrong {
		t.Errorf("another error = %v", err)
	}
}

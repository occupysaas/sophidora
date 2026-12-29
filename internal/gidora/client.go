package gidora

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

var issueKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[1-9][0-9]*$`)

var (
	errUnauthorized = errors.New("gidora rejected access token")
	errBadJQL       = errors.New("gidora rejected jql")
)

type jqlBadError struct {
	message string
}

func (e *jqlBadError) Error() string { return e.message }
func (e *jqlBadError) Unwrap() error { return errBadJQL }

type gidoraIssueBean struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  *struct {
			Name           string `json:"name"`
			StatusCategory *struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		IssueType *struct {
			Name string `json:"name"`
		} `json:"issuetype"`
		Assignee *struct {
			DisplayName string `json:"displayName"`
		} `json:"assignee"`
	} `json:"fields"`
}

type gidoraSearchResult struct {
	Issues        []gidoraIssueBean `json:"issues"`
	IsLast        bool              `json:"isLast"`
	NextPageToken string            `json:"nextPageToken"`
}

type gidoraErrorBody struct {
	ErrorMessages []string          `json:"errorMessages"`
	Errors        map[string]string `json:"errors"`
}

func (s *Service) mapIssue(bean gidoraIssueBean) api.GidoraIssue {
	out := api.GidoraIssue{
		Key:     bean.Key,
		Summary: bean.Fields.Summary,
		Url:     s.cfg.URL + "/browse/" + url.PathEscape(bean.Key),
	}
	if bean.Fields.Status != nil {
		out.Status = bean.Fields.Status.Name
		if bean.Fields.Status.StatusCategory != nil {
			out.StatusCategory = bean.Fields.Status.StatusCategory.Key
		}
	}
	if bean.Fields.IssueType != nil {
		out.IssueType = bean.Fields.IssueType.Name
	}
	if bean.Fields.Assignee != nil {
		out.Assignee = bean.Fields.Assignee.DisplayName
	}
	return out
}

func (s *Service) withToken(ctx context.Context, userID string, call func(token string) error) (connected bool, err error) {
	token, ok, err := s.accessToken(ctx, userID, "")
	if err != nil || !ok {
		return false, err
	}
	err = call(token)
	if !errors.Is(err, errUnauthorized) {
		return true, err
	}
	// Access token was rejected (expired/revoked early); refresh once under lock and retry.
	token, ok, err = s.accessToken(ctx, userID, token)
	if err != nil || !ok {
		return false, err
	}
	err = call(token)
	if errors.Is(err, errUnauthorized) {
		// Grant was revoked on Gidora even after refresh.
		_, _ = s.DB.Exec(ctx, "DELETE FROM gidora_tokens WHERE user_id = $1", userID)
		return false, nil
	}
	return true, err
}

func (s *Service) issues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		return errDisabled
	}
	in, err := httpapi.Read[api.GidoraIssuesRequest](w, r)
	if err != nil {
		return err
	}
	if len(in.Keys) == 0 || len(in.Keys) > maxKeys {
		return httpapi.Invalid(map[string]string{"keys": "Send between 1 and 50 issue keys."})
	}
	seen := make(map[string]bool, len(in.Keys))
	keys := make([]string, 0, len(in.Keys))
	for _, raw := range in.Keys {
		if !issueKeyRe.MatchString(raw) {
			return httpapi.Invalid(map[string]string{"keys": "Each key must look like PROJ-123."})
		}
		if !seen[raw] {
			seen[raw] = true
			keys = append(keys, raw)
		}
	}

	found := map[string]api.GidoraIssue{}
	connected, err := s.withToken(r.Context(), u.ID, func(token string) error {
		clear(found)
		jql := "key IN (" + strings.Join(keys, ", ") + ")"
		res, err := s.runJQL(r.Context(), token, jql, len(keys))
		if errors.Is(err, errBadJQL) {
			// If Gidora rejects the batch because one key belongs to an unknown or
			// invisible project, look up each key individually so valid issues still render.
			for _, key := range keys {
				bean, ok, fetchErr := s.fetchIssue(r.Context(), token, key)
				if fetchErr != nil {
					return fetchErr
				}
				if ok {
					found[bean.Key] = s.mapIssue(bean)
				}
			}
			return nil
		}
		if err != nil {
			return err
		}
		for _, bean := range res.Issues {
			if seen[bean.Key] {
				found[bean.Key] = s.mapIssue(bean)
			}
		}
		return nil
	})
	if err != nil {
		return httpapi.Fail(http.StatusBadGateway, "Gidora could not be reached.")
	}
	httpapi.JSON(w, http.StatusOK, api.GidoraIssuesResponse{Connected: connected, Issues: found})
	return nil
}

func (s *Service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		return errDisabled
	}
	in, err := httpapi.Read[api.GidoraSearchRequest](w, r)
	if err != nil {
		return err
	}
	jql := strings.TrimSpace(in.Jql)
	if jql == "" || utf8.RuneCountInString(jql) > maxJQL || strings.ContainsRune(jql, 0) {
		return httpapi.Invalid(map[string]string{"jql": "Enter a JQL query up to 1000 characters."})
	}
	limit := defaultLimit
	if in.Limit != nil {
		if *in.Limit < 1 || *in.Limit > maxKeys {
			return httpapi.Invalid(map[string]string{"limit": "Choose between 1 and 50 issues."})
		}
		limit = *in.Limit
	}

	var result gidoraSearchResult
	connected, err := s.withToken(r.Context(), u.ID, func(token string) error {
		var searchErr error
		result, searchErr = s.runJQL(r.Context(), token, jql, limit)
		return searchErr
	})
	var bad *jqlBadError
	if errors.As(err, &bad) {
		return httpapi.Invalid(map[string]string{"jql": bad.message})
	}
	if err != nil {
		return httpapi.Fail(http.StatusBadGateway, "Gidora could not be reached.")
	}
	if !connected {
		httpapi.JSON(w, http.StatusOK, api.GidoraSearchResponse{Connected: false, Issues: []api.GidoraIssue{}, HasMore: false})
		return nil
	}
	issues := make([]api.GidoraIssue, 0, len(result.Issues))
	for _, bean := range result.Issues {
		issues = append(issues, s.mapIssue(bean))
	}
	hasMore := !result.IsLast || result.NextPageToken != ""
	httpapi.JSON(w, http.StatusOK, api.GidoraSearchResponse{Connected: true, Issues: issues, HasMore: hasMore})
	return nil
}

func (s *Service) runJQL(ctx context.Context, token, jql string, maxResults int) (gidoraSearchResult, error) {
	var out gidoraSearchResult
	payload, err := json.Marshal(map[string]any{
		"jql":        jql,
		"maxResults": maxResults,
		"fields":     []string{"summary", "status", "issuetype", "assignee"},
	})
	if err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.URL+"/rest/api/3/search/jql", bytes.NewReader(payload))
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readLimited(resp.Body)
	if err != nil {
		return out, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(body, &out); err != nil {
			return out, err
		}
		return out, nil
	case http.StatusUnauthorized:
		return out, errUnauthorized
	case http.StatusBadRequest:
		return out, &jqlBadError{message: extractGidoraError(body)}
	default:
		return out, fmt.Errorf("gidora search returned %d", resp.StatusCode)
	}
}

func (s *Service) fetchIssue(ctx context.Context, token, key string) (gidoraIssueBean, bool, error) {
	var out gidoraIssueBean
	endpoint := s.cfg.URL + "/rest/api/3/issue/" + url.PathEscape(key) + "?fields=summary,status,issuetype,assignee"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return out, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return out, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readLimited(resp.Body)
	if err != nil {
		return out, false, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(body, &out); err != nil {
			return out, false, err
		}
		return out, true, nil
	case http.StatusUnauthorized:
		return out, false, errUnauthorized
	case http.StatusForbidden, http.StatusNotFound:
		return out, false, nil
	default:
		return out, false, fmt.Errorf("gidora issue lookup returned %d", resp.StatusCode)
	}
}

func extractGidoraError(body []byte) string {
	var parsed gidoraErrorBody
	if err := json.Unmarshal(body, &parsed); err == nil {
		if len(parsed.ErrorMessages) > 0 && strings.TrimSpace(parsed.ErrorMessages[0]) != "" {
			return strings.TrimSpace(parsed.ErrorMessages[0])
		}
		for _, msg := range parsed.Errors {
			if strings.TrimSpace(msg) != "" {
				return strings.TrimSpace(msg)
			}
		}
	}
	return "The JQL query is not valid."
}

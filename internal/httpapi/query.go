package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Query reads a request's parameters. It remembers what is wrong with them, for
// Err. A parameter that nobody read is wrong too: a program that sends one we
// don't support must not take the answer for what it asked.
type Query struct {
	values   url.Values
	read     map[string]bool
	problems map[string]string
}

// ReadQuery starts reading the parameters of r.
func ReadQuery(r *http.Request) *Query {
	q := &Query{read: map[string]bool{}, problems: map[string]string{}}
	var err error
	if q.values, err = url.ParseQuery(r.URL.RawQuery); err != nil {
		q.problems["query"] = "The address isn't encoded correctly."
	}
	return q
}

// Err returns a 400 if anything was wrong. Call it after reading everything.
func (q *Query) Err() error {
	for name := range q.values {
		if !q.read[name] {
			q.problems[name] = "This parameter isn't supported here."
		}
	}
	if len(q.problems) > 0 {
		return Invalid(q.problems)
	}
	return nil
}

// Text returns a parameter, or empty text if it wasn't sent.
func (q *Query) Text(name string) string {
	q.read[name] = true
	if len(q.values[name]) > 1 {
		q.problems[name] = "Send it once."
	}
	return q.values.Get(name)
}

// Has says whether a parameter was sent.
func (q *Query) Has(name string) bool { return q.values.Has(name) }

// Wrong remembers a problem that the caller found.
func (q *Query) Wrong(name, message string) { q.problems[name] = message }

// Bool returns a parameter that is true or false, and false if it wasn't sent.
func (q *Query) Bool(name string) bool { return q.OneOf(name, "true", "false") == "true" }

// Refuse is for a parameter that only works if it is false so far.
func (q *Query) Refuse(name, message string) {
	if q.Bool(name) {
		q.problems[name] = message
	}
}

// Several returns the values of a parameter that must all be among these. It is
// nil if the parameter wasn't sent.
func (q *Query) Several(name string, allowed ...string) []string {
	values := q.List(name, len(allowed))
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			q.problems[name] = "Each must be one of: " + strings.Join(allowed, ", ") + "."
		}
	}
	return values
}

// OneOf returns a parameter that must be one of these values, or empty text if
// it wasn't sent.
func (q *Query) OneOf(name string, allowed ...string) string {
	value := q.Text(name)
	if q.values.Has(name) && !slices.Contains(allowed, value) {
		q.problems[name] = "It must be one of: " + strings.Join(allowed, ", ") + "."
	}
	return value
}

// Int returns a whole number between low and high, or standard if it wasn't sent.
func (q *Query) Int(name string, standard, low, high int) int {
	value := q.Text(name)
	if !q.values.Has(name) {
		return standard
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		q.problems[name] = fmt.Sprintf("It must be a whole number from %d to %d.", low, high)
		return standard
	}
	return n
}

// List returns the values of a parameter that can be repeated or separated by
// commas. It is nil if the parameter wasn't sent, and never nil if it was.
func (q *Query) List(name string, most int) []string {
	q.read[name] = true
	if !q.values.Has(name) {
		return nil
	}
	all := strings.Split(strings.Join(q.values[name], ","), ",")
	if len(all) > most {
		q.problems[name] = fmt.Sprintf("It can have at most %d values.", most)
	}
	return all
}

// IDs is List for ids.
func (q *Query) IDs(name string, most int) []int64 {
	texts := q.List(name, most)
	if texts == nil {
		return nil
	}
	ids := make([]int64, len(texts))
	for i, text := range texts {
		var ok bool
		if ids[i], ok = ParseID(text); !ok {
			q.problems[name] = "Every id must be a number."
		}
	}
	return ids
}

// ParseID reads an id: a number from 1, without zeros in front.
func ParseID(text string) (int64, bool) {
	id, err := strconv.ParseInt(text, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == text
}

// PathID reads the id in a path such as /spaces/{id}.
func PathID(r *http.Request) (int64, error) {
	id, ok := ParseID(r.PathValue("id"))
	if !ok {
		return 0, Invalid(map[string]string{"id": "It must be a number."})
	}
	return id, nil
}

// Cursor is the last item of a part of a list. The next part starts after it,
// so an item is neither skipped nor repeated when others come or go.
type Cursor struct {
	Sort  string `json:"s"`
	Value string `json:"v,omitempty"` // what the list is sorted by, if not the id
	ID    int64  `json:"i"`
}

// Cursor returns where the wanted part starts, or nil for the first one.
func (q *Query) Cursor(sort string) *Cursor {
	text := q.Text("cursor")
	if !q.values.Has("cursor") {
		return nil
	}
	var c Cursor
	data, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || json.Unmarshal(data, &c) != nil || c.Sort != sort {
		q.problems["cursor"] = "Use the one from the answer before, with the same sort."
	}
	return &c
}

// Next returns the address of the part after last, and says so in a header.
func (q *Query) Next(w http.ResponseWriter, r *http.Request, last Cursor) string {
	data, _ := json.Marshal(last) // it only has text and a number
	values := url.Values{}
	for name, value := range q.values {
		values[name] = value
	}
	values.Set("cursor", base64.RawURLEncoding.EncodeToString(data))
	next := r.URL.EscapedPath() + "?" + values.Encode()
	w.Header().Set("Link", "<"+next+`>; rel="next"`)
	return next
}

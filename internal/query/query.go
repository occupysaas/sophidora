// Package query reads searches that programs write in Confluence's query language,
// CQL. It is adapted from Gidora's parser for JQL. docs/search-queries.md says what it knows.
package query

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Position counts lines and Unicode characters from one.
type Position struct{ Line, Column int }

// Error says what is wrong with a query, and where.
type Error struct {
	Pos     Position
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("Line %d, column %d: %s.", e.Pos.Line, e.Pos.Column, e.Message)
}

func (pos Position) errorf(format string, args ...any) error {
	return &Error{pos, fmt.Sprintf(format, args...)}
}

// Query is what to find, and in which order.
type Query struct {
	Where   *Expr // nil finds everything
	OrderBy []Sort
}

type Sort struct {
	Field Field
	Desc  bool
}

// Expr is a comparison (Field and Values), And or Or (Left and Right), or Not (Right only).
type Expr struct {
	Op          Operator
	Left, Right *Expr
	Field       Field
	Values      []Value
}

type (
	Field    string
	Operator string
	kind     int
)

const (
	And          Operator = "AND"
	Or           Operator = "OR"
	Not          Operator = "NOT"
	Equal        Operator = "="
	NotEqual     Operator = "!="
	Match        Operator = "~"
	NotMatch     Operator = "!~"
	Less         Operator = "<"
	LessEqual    Operator = "<="
	Greater      Operator = ">"
	GreaterEqual Operator = ">="
	In           Operator = "IN"
	NotIn        Operator = "NOT IN"
)

const (
	words kind = iota // looked up word by word
	title
	content
	person
	date
	name
)

// Value has what its field compares: an ID for content, From and To for dates,
// Terms for ~, and else a Text.
type Value struct {
	Text string
	ID   int64
	// From is the first moment, and To the one after the last.
	From, To time.Time
	Terms    []Term
	pos      Position
}

// Term is a word, or several next to each other. Prefix also finds longer words.
type Term struct {
	Text           string
	Phrase, Prefix bool
}

var kinds = map[Field]kind{
	"ancestor": content, "content": content, "id": content, "parent": content,
	"contributor": person, "creator": person, "owner": person, "watcher": person,
	"created": date, "lastmodified": date,
	"label": name, "space": name, "type": name,
	"text": words, "title": title,
}

// later are fields that Confluence has and we don't yet.
var later = []string{"favorite", "favourite", "fileextension", "macro", "mention", "pagestatus", "subtype"}

var operators = map[kind][]Operator{
	words:   {Match, NotMatch},
	title:   {Equal, NotEqual, Match, NotMatch, In, NotIn},
	date:    {Equal, NotEqual, Greater, GreaterEqual, Less, LessEqual},
	content: {Equal, NotEqual, In, NotIn}, person: {Equal, NotEqual, In, NotIn}, name: {Equal, NotEqual, In, NotIn},
}

// sortable have one value each.
var sortable = []Field{"created", "id", "lastmodified", "space", "title", "type"}

// types are those of Confluence. Only the first two can be found here. We have none
// of the others, so asking for them finds nothing.
var types = []string{"page", "attachment", "blogpost", "database", "embed", "folder", "whiteboard"}

const (
	maxDepth       = 50
	maxValues      = 1000
	maxComparisons = 100
)

type parser struct {
	tokens      []token
	me          string
	now         time.Time
	values      int
	comparisons int
}

func (p *parser) peek() token { return p.tokens[0] }

func (p *parser) take() token {
	t := p.peek()
	if t.kind != end {
		p.tokens = p.tokens[1:]
	}
	return t
}

func (p *parser) accept(s string) bool {
	if !p.peek().is(s) {
		return false
	}
	p.take()
	return true
}

// Parse reads a query of the person me. What it finds wrong is an *Error.
func Parse(input, me string, now time.Time) (*Query, error) {
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	p := parser{tokens: tokens, me: me, now: now.UTC()}
	q := new(Query)
	if p.peek().kind == end {
		return nil, p.peek().pos.errorf("say what to look for")
	}
	if !p.peek().is("ORDER") {
		if q.Where, err = p.expr(0); err != nil {
			return nil, err
		}
	}
	if p.accept("ORDER") {
		if !p.accept("BY") {
			return nil, p.peek().pos.errorf("expected BY after ORDER")
		}
		for {
			pos := p.peek().pos
			field, err := p.field()
			if err != nil {
				return nil, err
			}
			if !slices.Contains(sortable, field) {
				return nil, pos.errorf("can't sort by %s, only by %s", field, list(sortable))
			}
			desc := p.accept("DESC")
			if !desc {
				p.accept("ASC")
			}
			q.OrderBy = append(q.OrderBy, Sort{field, desc})
			if len(q.OrderBy) > len(sortable) {
				return nil, pos.errorf("this sorts by the same field twice")
			}
			if !p.accept(",") {
				break
			}
		}
		if p.peek().kind != end {
			return nil, p.peek().pos.errorf("expected ASC, DESC, a comma or the end")
		}
	}
	if p.peek().kind != end {
		return nil, p.peek().pos.errorf("expected AND, OR, ORDER BY or the end")
	}
	return q, nil
}

func list[T ~string](all []T) string {
	var out []string
	for _, one := range all {
		out = append(out, string(one))
	}
	return strings.Join(out, ", ")
}

// expr goes from left to right: AND doesn't come before OR. The public documentation
// says so, and it is different in JQL.
func (p *parser) expr(depth int) (*Expr, error) {
	left, err := p.term(depth)
	for err == nil {
		op := And
		if !p.accept("AND") {
			if op = Or; !p.accept("OR") {
				return left, nil
			}
		}
		var right *Expr
		right, err = p.term(depth)
		left = &Expr{Op: op, Left: left, Right: right}
	}
	return nil, err
}

func (p *parser) term(depth int) (*Expr, error) {
	pos := p.peek().pos
	if depth == maxDepth {
		return nil, pos.errorf("use at most %d levels of parentheses and NOT", maxDepth)
	}
	if p.accept("(") {
		e, err := p.expr(depth + 1)
		if err == nil && !p.accept(")") {
			err = p.peek().pos.errorf("expected AND, OR or )")
		}
		return e, err
	}
	if p.accept("NOT") {
		e, err := p.term(depth + 1)
		return &Expr{Op: Not, Right: e}, err
	}
	return p.comparison()
}

func (p *parser) field() (Field, error) {
	t := p.take()
	if t.kind != word {
		return "", t.pos.errorf("expected a field, such as title")
	}
	field := Field(strings.ToLower(t.text))
	if _, ok := kinds[field]; !ok {
		before, _, _ := strings.Cut(string(field), ".")
		if slices.Contains(later, before) || before != string(field) && kinds[Field(before)] == person || before == "user" {
			return "", t.pos.errorf("the field %s isn't supported yet", field)
		}
		var known []Field
		for f := range kinds {
			known = append(known, f)
		}
		slices.Sort(known)
		return "", t.pos.errorf("there is no field %q. There are %s", t.text, list(known))
	}
	if field == "content" {
		field = "id"
	}
	return field, nil
}

func (p *parser) comparison() (*Expr, error) {
	pos := p.peek().pos
	if p.comparisons++; p.comparisons > maxComparisons {
		return nil, pos.errorf("a query can have at most %d comparisons. IN takes several values", maxComparisons)
	}
	field, err := p.field()
	if err != nil {
		return nil, err
	}
	e := &Expr{Field: field}
	t := p.take()
	e.Op = Operator(strings.ToUpper(t.text))
	if e.Op == Not && t.kind == word && p.accept("IN") {
		e.Op = NotIn
	}
	if allowed := operators[kinds[field]]; t.kind == quoted || !slices.Contains(allowed, e.Op) {
		return nil, t.pos.errorf("%s needs one of %s", field, strings.Join(strings.Split(list(allowed), ", "), "  "))
	}
	if e.Op != In && e.Op != NotIn {
		v, err := p.value(field, e.Op)
		e.Values = []Value{v}
		return e, err
	}
	if !p.accept("(") {
		if t := p.take(); t.kind == word && p.peek().is("(") {
			return nil, t.pos.errorf("the function %s() isn't supported yet", t.text)
		}
		return nil, p.peek().pos.errorf("expected ( before the values")
	}
	for {
		v, err := p.value(field, e.Op)
		if err != nil {
			return nil, err
		}
		e.Values = append(e.Values, v)
		if !p.accept(",") {
			break
		}
	}
	if !p.accept(")") {
		return nil, p.peek().pos.errorf("expected a comma or ) after the value")
	}
	return e, nil
}

var (
	accountID = regexp.MustCompile(`^[0-9a-f]{8}-?([0-9a-f]{4}-?){3}[0-9a-f]{12}$`)
	increment = regexp.MustCompile(`^([+-]?)([0-9]{1,4})([yMwdhm])$`)
	bare      = regexp.MustCompile(`^[^\s;\[\]{}?*%#$^]+$`)
)

func (p *parser) value(field Field, op Operator) (v Value, err error) {
	t := p.take()
	if p.values++; p.values > maxValues {
		return v, t.pos.errorf("a query can have at most %d values", maxValues)
	}
	if t.kind == word && p.peek().is("(") {
		return p.function(t, field)
	}
	if t.kind != quoted && (t.kind != word || t.is("AND") || t.is("OR") || t.is("NOT") || t.is("ORDER") || t.is("IN")) {
		return v, t.pos.errorf("expected a value for %s", field)
	}
	if t.kind == word && !bare.MatchString(t.text) {
		return v, t.pos.errorf("put quotes around %s", t.text)
	}
	if strings.ContainsRune(t.text, 0) {
		return v, t.pos.errorf("this character can't be searched")
	}
	v = Value{Text: t.text, pos: t.pos}
	switch kind := kinds[field]; {
	case op == Match || op == NotMatch:
		v.Terms, err = terms(t)
	case kind == content:
		if v.ID, err = strconv.ParseInt(t.text, 10, 64); err != nil || v.ID <= 0 {
			return v, t.pos.errorf("%s needs a number", field)
		}
	case kind == person:
		if !accountID.MatchString(t.text) {
			return v, t.pos.errorf("%s needs the id of an account, or currentUser()", field)
		}
		if field == "watcher" && strings.ReplaceAll(t.text, "-", "") != strings.ReplaceAll(p.me, "-", "") {
			return v, t.pos.errorf("only your own watched pages can be searched, with currentUser()")
		}
	case kind == date:
		err = v.readDate(t)
	case field == "type":
		v.Text = strings.ToLower(t.text)
		if v.Text == "comment" {
			return v, t.pos.errorf("comments can't be searched yet")
		}
		if !slices.Contains(types, v.Text) {
			return v, t.pos.errorf("there is no type %q. There are page and attachment", t.text)
		}
	}
	return v, err
}

func (v *Value) readDate(t token) error {
	text := strings.ReplaceAll(t.text, "/", "-")
	for layout, length := range map[string]time.Duration{"2006-01-02": 24 * time.Hour, "2006-01-02 15:04": time.Minute} {
		if at, err := time.Parse(layout, text); err == nil && at.Year() > 0 {
			v.From, v.To = at, at.Add(length)
			return nil
		}
	}
	return t.pos.errorf("expected a date, such as \"2026-12-31\" or \"2026-12-31 09:00\"")
}

func (p *parser) function(t token, field Field) (v Value, err error) {
	p.take()
	argument := ""
	if a := p.peek(); a.kind == quoted || a.kind == word {
		argument = p.take().text
	} else if (a.is("+") || a.is("-")) && a.kind == symbol {
		return v, a.pos.errorf("put quotes around the time")
	}
	if !p.accept(")") {
		return v, p.peek().pos.errorf("expected ) after %s(", t.text)
	}
	v.pos = t.pos
	name := strings.ToLower(t.text)
	if name == "currentuser" {
		if kinds[field] != person || argument != "" {
			return v, t.pos.errorf("currentUser() is for people, and has nothing in its parentheses")
		}
		v.Text = p.me
		return v, nil
	}
	day := time.Date(p.now.Year(), p.now.Month(), p.now.Day(), 0, 0, 0, 0, time.UTC)
	starts := map[string]struct {
		at                 time.Time
		years, months, day int
	}{
		"ofday":   {day, 0, 0, 1},
		"ofweek":  {day.AddDate(0, 0, -(int(day.Weekday())+6)%7), 0, 0, 7}, // from Monday
		"ofmonth": {day.AddDate(0, 0, 1-day.Day()), 0, 1, 0},
		"ofyear":  {time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC), 1, 0, 0},
	}
	unit, start := strings.CutPrefix(name, "start")
	if !start {
		unit, _ = strings.CutPrefix(name, "end")
	}
	from, ok := starts[unit]
	if name != "now" && (!ok || unit == name) {
		return v, t.pos.errorf("the function %s() isn't supported yet", t.text)
	}
	if kinds[field] != date {
		return v, t.pos.errorf("%s() is for dates", t.text)
	}
	at := from.at
	if name == "now" {
		at = p.now
	}
	if argument != "" {
		m := increment.FindStringSubmatch(argument)
		if m == nil {
			return v, t.pos.errorf("expected a time in the parentheses, such as \"-4w\". The units are y, M, w, d, h and m")
		}
		n, _ := strconv.Atoi(m[1] + m[2])
		switch m[3] {
		case "y":
			at = at.AddDate(n, 0, 0)
		case "M":
			at = at.AddDate(0, n, 0)
		case "w":
			at = at.AddDate(0, 0, 7*n)
		case "d":
			at = at.AddDate(0, 0, n)
		case "h":
			at = at.Add(time.Duration(n) * time.Hour)
		case "m":
			at = at.Add(time.Duration(n) * time.Minute)
		}
	}
	// The smallest step of PostgreSQL.
	const step = time.Microsecond
	if name != "now" && !start {
		at = at.AddDate(from.years, from.months, from.day).Add(-step)
	}
	if at.Year() < 1 || at.Year() > 9999 {
		return v, t.pos.errorf("this time is too far away")
	}
	v.From, v.To = at, at.Add(step)
	return v, nil
}

// terms takes the text after ~ apart: words, and "several words" next to each other.
func terms(t token) (out []Term, err error) {
	for i, part := range strings.Split(t.text, `"`) {
		if i%2 == 1 {
			if strings.TrimSpace(part) != "" {
				out = append(out, Term{Text: part, Phrase: true})
			}
			continue
		}
		for _, w := range strings.Fields(part) {
			text, prefix := strings.CutSuffix(w, "*")
			if strings.ContainsAny(text, "*?") || strings.HasSuffix(text, "~") {
				return nil, t.pos.errorf("only a * at the end of a word is supported yet, not %s", w)
			}
			if text == "" {
				return nil, t.pos.errorf("write the beginning of a word before the *")
			}
			out = append(out, Term{Text: text, Prefix: prefix})
		}
	}
	if len(out) == 0 {
		return nil, t.pos.errorf("say which words to look for")
	}
	return out, nil
}

// Fail is an error about a value that only whoever runs the query can find.
func (v Value) Fail(message string) error { return v.pos.errorf("%s", message) }

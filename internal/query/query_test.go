package query

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const me = "0197f0aa000070008000000000000001"

var now = time.Date(2026, 3, 31, 14, 30, 5, 0, time.UTC) // a Tuesday

func (e *Expr) String() string {
	switch {
	case e == nil:
		return "all"
	case e.Op == Not:
		return "NOT(" + e.Right.String() + ")"
	case e.Left != nil:
		return "(" + e.Left.String() + " " + string(e.Op) + " " + e.Right.String() + ")"
	}
	var values []string
	for _, v := range e.Values {
		switch {
		case v.Terms != nil:
			values = append(values, fmt.Sprint(v.Terms))
		case !v.From.IsZero():
			values = append(values, v.From.Format("2006-01-02T15:04:05.999999")+"/"+v.To.Format("2006-01-02T15:04:05.999999"))
		case v.ID != 0:
			values = append(values, fmt.Sprint(v.ID))
		default:
			values = append(values, v.Text)
		}
	}
	return string(e.Field) + string(e.Op) + strings.Join(values, ",")
}

func TestParse(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{
		`type = page`:                                "type=page",
		`TYPE=Page AND Space in (DEV, "3C")`:         "(type=page AND spaceINDEV,3C)",
		`label = a or label = b and space = c`:       "((label=a OR label=b) AND space=c)",
		`label = a or (label = b and space = c)`:     "(label=a OR (label=b AND space=c))",
		`not label = a and not (id = 1 or parent=2)`: "(NOT(label=a) AND NOT((id=1 OR parent=2)))",
		`content not in (1, 2)`:                      "idNOT IN1,2",
		`title ~ "win* \"hello dolly\" x"`:           "title~[{win false true} {hello dolly true false} {x false false}]",
		`text !~ 'it\'s'`:                            "text!~[{it's false false}]",
		`creator = currentUser()`:                    "creator=" + me,
		`watcher = "` + me + `"`:                     "watcher=" + me,
		`order by created desc, title`:               "all [{created true} {title false}]",
		`type = page ORDER BY id ASC`:                "type=page [{id false}]",
		`created = 2026-01-02`:                       "created=2026-01-02T00:00:00/2026-01-03T00:00:00",
		`created >= "2026/01/02 09:05"`:              "created>=2026-01-02T09:05:00/2026-01-02T09:06:00",
		`created > now("-4w")`:                       "created>2026-03-03T14:30:05/2026-03-03T14:30:05.000001",
		`created > now(-1h)`:                         "created>2026-03-31T13:30:05/2026-03-31T13:30:05.000001",
		`lastModified > startOfDay()`:                "lastmodified>2026-03-31T00:00:00/2026-03-31T00:00:00.000001",
		`created > startOfWeek("-1w")`:               "created>2026-03-23T00:00:00/2026-03-23T00:00:00.000001",
		`created > startOfMonth("-1M")`:              "created>2026-02-01T00:00:00/2026-02-01T00:00:00.000001",
		`created < endOfMonth("-1M")`:                "created<2026-02-28T23:59:59.999999/2026-03-01T00:00:00",
		`created < endOfYear("+1y")`:                 "created<2027-12-31T23:59:59.999999/2028-01-01T00:00:00",
	} {
		q, err := Parse(input, me, now)
		if err != nil {
			t.Errorf("%s: %v", input, err)
			continue
		}
		got := q.Where.String()
		if q.OrderBy != nil {
			got += " " + fmt.Sprint(q.OrderBy)
		}
		if got != want {
			t.Errorf("%s\n got %s\nwant %s", input, got, want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{
		``:                                       "Line 1, column 1: say what to look for.",
		"type = page\n and nothing = 1":          `Line 2, column 6: there is no field "nothing". There are ancestor,`,
		`macro = jira`:                           "column 1: the field macro isn't supported yet.",
		`creator.fullname ~ "x"`:                 "isn't supported yet",
		`space in favouriteSpaces()`:             "the function favouriteSpaces() isn't supported yet",
		`space = currentSpace()`:                 "the function currentSpace() isn't supported yet",
		`type = comment`:                         "column 8: comments can't be searched yet",
		`type = car`:                             "there is no type",
		`text = a`:                               "text needs one of ~  !~",
		`created ~ a`:                            "created needs one of",
		`created = yesterday`:                    "expected a date",
		`created = 2026-02-30`:                   "expected a date",
		`created > now("1x")`:                    "expected a time",
		`created > startOfDay("-9999y")`:         "too far away",
		`id = a`:                                 "id needs a number",
		`creator = "ada@example.com"`:            "needs the id of an account",
		`watcher = ` + me[:31] + `2`:             "only your own watched pages",
		`title = currentUser()`:                  "currentUser() is for people",
		`title ~ "te?t"`:                         "only a * at the end",
		`title ~ "*a"`:                           "only a * at the end",
		`title ~ "a~"`:                           "only a * at the end",
		`title ~ ""`:                             "say which words",
		`title ~ win*`:                           "put quotes around win*",
		`title = "a`:                             "expected a closing",
		`title = and`:                            "expected a value for title",
		`(type = page`:                           "expected AND, OR or )",
		`type = page type = page`:                "expected AND, OR, ORDER BY or the end",
		`type = page order by label`:             "can't sort by label",
		`type in page`:                           "expected ( before the values",
		"title = \"a\x00\"":                      "can't be searched",
		strings.Repeat("(", 60) + "type=page":    "at most 50 levels",
		strings.Repeat("not ", 60) + "id=1":      "at most 50 levels",
		strings.Repeat("id=1 or ", 101) + "id=1": "at most 100 comparisons",
		"id in (" + strings.Repeat("1,", 1001) + "1)":     "at most 1000 values",
		"title = \"" + strings.Repeat("a", 10_000) + "\"": "at most 10000 characters",
	} {
		q, err := Parse(input, me, now)
		if err == nil {
			t.Errorf("%.60s gives %v", input, q.Where)
		} else if !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s\n got %v\nwant %s", input, err, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(`type = page and (title ~ "a b*" or created > now("-1w")) order by title`)
	f.Fuzz(func(t *testing.T, input string) {
		if q, err := Parse(input, me, now); (q == nil) == (err == nil) {
			t.Error(q, err)
		}
	})
}

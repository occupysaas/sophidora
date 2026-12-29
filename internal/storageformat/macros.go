package storageformat

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// naming is the parameter in which a macro names a page. An empty name is the
// parameter without one.
var naming = map[string]string{"include": "", "excerpt-include": "", "children": "page"}

// withSpace is a title in a parameter with the key of its space, such as WORK:Plan.
var withSpace = regexp.MustCompile(`^(~?[A-Za-z0-9_.-]+):(\S.*)$`)

// pageOf reads which page a macro names, as a text or as a link.
func pageOf(attrs map[string]any) (l Link, ok bool) {
	named, ok := naming[get[string](attrs, "name")]
	if !ok {
		return l, false
	}
	all := get[[]parameter](attrs, "parameters")
	at := slices.IndexFunc(all, func(p parameter) bool { return p.Name == named })
	if at < 0 {
		return l, false
	}
	l = Link{attrs: attrs, parameter: at + 1}
	if p := all[at]; p.Source != "" {
		e := pageIn(p.Source)
		if e == nil {
			return l, false
		}
		l.Space, l.Title = e.attrs["ri:space-key"], e.attrs["ri:content-title"]
	} else if found := withSpace.FindStringSubmatch(p.Value); found != nil {
		l.Space, l.Title = found[1], found[2]
	} else {
		l.Title = p.Value
	}
	return l, l.Title != "" && l.Title != "/"
}

// pageIn finds the page that a parameter leads to.
func pageIn(source string) *element {
	e, err := parse(source)
	if err != nil {
		return nil
	}
	for {
		at := slices.IndexFunc(e.children, func(c *element) bool { return c.name == "ac:link" || c.name == "ri:page" })
		if at < 0 {
			return nil
		}
		e = e.children[at]
		if e.name == "ri:page" {
			return e
		}
	}
}

// renamePage gives the page in the parameter of a macro another title.
func (l Link) renamePage(space, title string) {
	all := slices.Clone(get[[]parameter](l.attrs, "parameters"))
	p := &all[l.parameter-1]
	if p.Source != "" {
		e := pageIn(p.Source)
		now := maps.Clone(e.attrs)
		now["ri:content-title"] = title
		if l.Space != "" {
			now["ri:space-key"] = space
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(tag(e.name, now, ""), "<"+e.name), "/>")
		// Only its opening tag changes. What is in it stays.
		end := strings.TrimPrefix(e.source, "<"+e.name)
		p.Source = strings.Replace(p.Source, e.source, "<"+e.name+inner+end[openingEnd(end):], 1)
	} else if l.Space != "" || withSpace.MatchString(title) {
		p.Value = space + ":" + title
	} else {
		p.Value = title
	}
	l.attrs["parameters"] = all
}

// openingEnd is where the > or /> of an opening tag begins.
func openingEnd(s string) int {
	var quote rune
	for i, c := range s {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			if i > 0 && s[i-1] == '/' {
				return i - 1
			}
			return i
		}
	}
	return len(s)
}

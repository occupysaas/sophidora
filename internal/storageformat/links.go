package storageformat

import (
	"iter"
	"maps"
	"regexp"
)

// Link is a link in a document to a page of the wiki, a macro that shows another
// page, or a mention of a person.
type Link struct {
	attrs map[string]any
	// parameter is the one of a macro that has the title, counted from 1. 0 is a link.
	parameter int
	// A page has a Title, and a Space if it isn't in the same one. PageID is there
	// instead if the link is an address of this site.
	Space, Title, PageID string
	// A person has an Account, or the UserKey that a self-hosted Confluence has.
	Account, UserKey string
}

var ownAddress = regexp.MustCompile(`^/pages/([1-9][0-9]{0,17})(?:[?#].*)?$`)

// Links goes through the links to pages and people. Links to files, spaces and
// other sites aren't among them.
func Links(doc *Node) iter.Seq[Link] {
	return func(yield func(Link) bool) {
		var walk func(n *Node) bool
		read := func(kind string, attrs map[string]any) bool {
			switch kind {
			case "link":
				if found := ownAddress.FindStringSubmatch(get[string](attrs, "href")); found != nil {
					return yield(Link{attrs: attrs, PageID: found[1]})
				}
			case "macro", "inlineMacro":
				if l, ok := pageOf(attrs); ok {
					return yield(l)
				}
			case "resourceLink":
				r := get[*resource](attrs, "resource")
				if r == nil {
					return true
				}
				l := Link{attrs: attrs}
				switch r.Name {
				case "ri:page":
					l.Space, l.Title = r.Attrs["ri:space-key"], r.Attrs["ri:content-title"]
				case "ri:user":
					l.Account, l.UserKey = r.Attrs["ri:account-id"], r.Attrs["ri:userkey"]
				}
				if l.Title+l.Account+l.UserKey != "" {
					return yield(l)
				}
			}
			return true
		}
		walk = func(n *Node) bool {
			if !read(n.Type, n.Attrs) {
				return false
			}
			for _, m := range n.Marks {
				if !read(m.Type, m.Attrs) {
					return false
				}
			}
			for _, c := range n.Content {
				if !walk(c) {
					return false
				}
			}
			return true
		}
		walk(doc)
	}
}

// Lead says where the link leads, for whoever shows it. It isn't stored.
func (l Link) Lead(id, name string) { l.attrs["to"], l.attrs["toName"] = id, name }

// Forget takes away what Lead said.
func (l Link) Forget() {
	delete(l.attrs, "to")
	delete(l.attrs, "toName")
}

// Rename gives a link to a page the title that the page has now, and its space
// if the link names one.
func (l Link) Rename(space, title string) {
	if l.parameter > 0 {
		l.renamePage(space, title)
		return
	}
	r := *get[*resource](l.attrs, "resource")
	r.Attrs = maps.Clone(r.Attrs)
	r.Attrs["ri:content-title"] = title
	if l.Space != "" {
		r.Attrs["ri:space-key"] = space
	}
	l.attrs["resource"] = &r
}

// MayHaveLinks says whether a stored document can have any, without reading it.
func MayHaveLinks(document []byte) bool { return mayLink.Match(document) }

var mayLink = regexp.MustCompile(`"(resourceLink|include|excerpt-include|children)"`)

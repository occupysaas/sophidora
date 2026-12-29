package storageformat

import (
	"html"
	"regexp"
	"strings"
)

var tags = regexp.MustCompile(`<!\[CDATA\[|\]\]>|<[^>]*>`)

// Words is what someone can read in a document, for search. Each block is on a
// line of its own. It also has the words in macros and content that we don't know.
func Words(doc *Node) string {
	var b strings.Builder
	line := func() {
		if s := b.String(); s != "" && !strings.HasSuffix(s, "\n") {
			b.WriteByte('\n')
		}
	}
	str := func(n *Node, name string) string {
		text, _ := n.Attrs[name].(string)
		return text
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		switch n.Type {
		case "text":
			b.WriteString(n.Text)
			return
		case "hardBreak":
			b.WriteByte('\n')
			return
		case "resourceLink":
			if r := get[*resource](n.Attrs, "resource"); r != nil {
				b.WriteString(r.Attrs["ri:content-title"])
			}
		case "image":
			b.WriteString(str(n, "alt"))
			return
		case "storage", "inlineStorage":
			// Without the tags, but with a space where one was.
			b.WriteString(html.UnescapeString(tags.ReplaceAllString(str(n, "source"), " ")))
		case "macro", "inlineMacro":
			b.WriteString(str(n, "body"))
			for _, p := range get[[]parameter](n.Attrs, "parameters") {
				if p.Name == "title" && p.Value != "" {
					b.WriteString(p.Value)
					if n.Type == "macro" {
						b.WriteByte('\n')
					}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
		if n.Type != "inlineStorage" && n.Type != "inlineMacro" {
			line()
		}
	}
	walk(doc)
	return strings.TrimSpace(b.String())
}

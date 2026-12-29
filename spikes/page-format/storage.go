// Package pageformat tries out how Sophidora could store pages. It turns
// Confluence's storage format into a document for the editor and back.
// It is a study, not product code: see README.md.
package pageformat

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// element is a parsed element, or a piece of text if name is empty.
type element struct {
	name     string // with its prefix, such as ac:link
	attrs    map[string]string
	children []*element
	text     string
	source   string
}

func qualified(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

const maxDepth = 200

// parse reads storage format. It has no root element, and uses the ac: and ri:
// prefixes and HTML's entities without declaring them.
func parse(source string) (*element, error) {
	const open, end = "<root>", "</root>"
	d := xml.NewDecoder(strings.NewReader(open + source + end))
	d.Entity = xml.HTMLEntity
	var stack []*element
	var starts []int64
	for {
		before := d.InputOffset()
		token, err := d.RawToken()
		if err == io.EOF {
			return nil, errors.New("an element is not closed")
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if len(stack) == maxDepth {
				return nil, errors.New("nested too deeply")
			}
			e := &element{name: qualified(t.Name), attrs: map[string]string{}}
			for _, a := range t.Attr {
				if _, twice := e.attrs[qualified(a.Name)]; twice {
					return nil, errors.New("an attribute is repeated")
				}
				e.attrs[qualified(a.Name)] = a.Value
			}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.children = append(top.children, e)
			}
			stack, starts = append(stack, e), append(starts, before)
		case xml.EndElement:
			top := stack[len(stack)-1]
			if top.name != qualified(t.Name) {
				return nil, fmt.Errorf("%s is closed as %s", top.name, qualified(t.Name))
			}
			last := len(stack) - 1
			from := int(starts[last]) - len(open)
			if last == 0 {
				if int(d.InputOffset()) != len(open)+len(source)+len(end) {
					return nil, errors.New("there is content after the end")
				}
				top.source = source
				return top, nil
			}
			top.source = source[from : int(d.InputOffset())-len(open)]
			stack, starts = stack[:last], starts[:last]
		case xml.CharData:
			top := stack[len(stack)-1]
			if n := len(top.children); n > 0 && top.children[n-1].name == "" {
				top.children[n-1].text += string(t)
			} else {
				top.children = append(top.children, &element{text: string(t)})
			}
		default:
			// Comments and instructions: the caller then keeps the page as it is.
			return nil, errors.New("the page has a comment or an instruction")
		}
	}
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\r", "&#13;").Replace(s)
}

func cdata(s string) string {
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

func tag(name string, attrs map[string]string, inner string) string {
	var b strings.Builder
	b.WriteString("<" + name)
	for _, k := range sortedKeys(attrs) {
		b.WriteString(" " + k + `="` + strings.NewReplacer("\n", "&#10;", "\t", "&#9;").Replace(escape(attrs[k])) + `"`)
	}
	if inner == "" {
		return b.String() + "/>"
	}
	return b.String() + ">" + inner + "</" + name + ">"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

var formats = map[string]bool{"strong": true, "b": true, "em": true, "i": true, "u": true, "code": true, "sub": true, "sup": true,
	"s": true, "del": true, "small": true, "big": true, "tt": true, "span": true}

// Elements that hold only other elements, so spaces between those mean nothing.
var structure = map[string]bool{"root": true, "ul": true, "ol": true, "table": true, "tbody": true, "thead": true, "tfoot": true, "tr": true, "colgroup": true,
	"ac:layout": true, "ac:layout-section": true, "ac:layout-cell": true, "ac:task-list": true, "ac:task": true,
	"ac:structured-macro": true, "ac:macro": true, "ac:rich-text-body": true, "ac:link": true, "ac:image": true, "ri:attachment": true}

var blocks = map[string]bool{"p": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "blockquote": true,
	"pre": true, "hr": true, "table": true, "div": true, "ac:layout": true, "ac:task-list": true}

func isMacro(e *element) bool { return e.name == "ac:structured-macro" || e.name == "ac:macro" }

func isBlock(e *element) bool {
	return blocks[e.name] || isMacro(e) && e.attrs["ac:name"] != "status"
}

// between says whether a text is only space between elements.
func between(parent, e *element) bool {
	return e.name == "" && strings.TrimSpace(e.text) == "" && !strings.Contains(e.text, "\u00a0") &&
		(structure[parent.name] || slices.ContainsFunc(parent.children, isBlock))
}

// canonical lists what a page says, one entry for each piece. Two pages with
// the same list differ only in how they are written: the order of attributes,
// parameters and formats, entities, CDATA and spaces between blocks.
func canonical(root *element) []string {
	type piece struct{ format, text string }
	var out []string
	var last *piece
	flush := func() {
		if last != nil {
			out = append(out, fmt.Sprintf("text %s %q", last.format, last.text))
			last = nil
		}
	}
	var walk func(parent *element, formatting []string)
	walk = func(parent *element, formatting []string) {
		children := parent.children
		if isMacro(parent) {
			children = slices.Clone(children)
			slices.SortStableFunc(children, func(a, b *element) int {
				return strings.Compare(a.attrs["ac:name"]+" "+a.name, b.attrs["ac:name"]+" "+b.name)
			})
		}
		for _, e := range children {
			format := strings.Join(formatting, "+")
			switch {
			case between(parent, e):
			case e.name == "":
				if last == nil || last.format != format {
					flush()
					last = &piece{format: format}
				}
				last.text += e.text
			case formats[e.name]:
				more := append(slices.Clone(formatting), tag(e.name, e.attrs, ""))
				slices.Sort(more)
				walk(e, slices.Compact(more))
			default:
				flush()
				out = append(out, "open "+format+" "+tag(e.name, e.attrs, ""))
				walk(e, nil)
				flush()
				out = append(out, "close "+e.name)
			}
		}
	}
	walk(root, nil)
	flush()
	return out
}

// Same says whether two pages in storage format say the same.
func Same(a, b string) bool {
	x, err := parse(a)
	if err != nil {
		return a == b
	}
	y, err := parse(b)
	return err == nil && slices.Equal(canonical(x), canonical(y))
}

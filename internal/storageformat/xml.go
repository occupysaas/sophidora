// Package storageformat turns Confluence's storage format into the document that
// Sophidora stores and edits, and back. Nothing is dropped: whatever a document
// can't express, it keeps as it was written. The design is in
// docs/superpowers/specs/2026-12-28-f3-page-format-study-design.md.
package storageformat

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
	// block says that one of the children is a block. Looking for it each time
	// would take forever in a page with many children.
	block bool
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
	// The text being read. It can come in many pieces, so they are joined once.
	var text strings.Builder
	endText := func() {
		if text.Len() > 0 {
			top := stack[len(stack)-1]
			top.children = append(top.children, &element{text: text.String()})
			text.Reset()
		}
	}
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
				endText()
				top := stack[len(stack)-1]
				top.children = append(top.children, e)
				top.block = top.block || isBlock(e)
			}
			stack, starts = append(stack, e), append(starts, before)
		case xml.EndElement:
			endText()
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
			text.Write(t)
		default:
			// Comments and instructions: the caller then keeps the page as it is.
			return nil, errors.New("the page has a comment or an instruction")
		}
	}
}

var (
	inText      = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\r", "&#13;")
	inAttribute = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\r", "&#13;", "\n", "&#10;", "\t", "&#9;")
)

func escape(s string) string { return inText.Replace(s) }

func cdata(s string) string {
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

func tag(name string, attrs map[string]string, inner string) string {
	var b strings.Builder
	b.WriteString("<" + name)
	for _, k := range sortedKeys(attrs) {
		b.WriteString(" " + k + `="` + inAttribute.Replace(attrs[k]) + `"`)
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

// partOfLine are the macros that are always part of a line.
var partOfLine = map[string]bool{"status": true, "anchor": true}

func isBlock(e *element) bool {
	return blocks[e.name] || isMacro(e) && !partOfLine[e.attrs["ac:name"]]
}

// between says whether a text is only space between elements.
func between(parent, e *element) bool {
	return e.name == "" && strings.TrimSpace(e.text) == "" && !strings.Contains(e.text, "\u00a0") &&
		(structure[parent.name] || parent.block)
}

// canonical lists what a page says, one entry for each piece. Two pages with
// the same list differ only in how they are written: the order of attributes,
// parameters and formats, entities, CDATA and spaces between blocks.
func canonical(root *element) []piece {
	var out []piece
	var text strings.Builder
	around := ""
	flush := func() {
		if text.Len() > 0 {
			out = append(out, piece{"text", around, text.String()})
			text.Reset()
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
		// Every piece shares this text, because it can be long.
		format := strings.Join(formatting, "+")
		for _, e := range children {
			switch {
			case between(parent, e):
			case e.name == "":
				if around != format {
					flush()
					around = format
				}
				text.WriteString(e.text)
			case formats[e.name] || e.name == markerElement:
				more := append(slices.Clone(formatting), tag(e.name, e.attrs, ""))
				slices.Sort(more)
				walk(e, slices.Compact(more))
			default:
				flush()
				out = append(out, piece{"open", strings.Join(slices.DeleteFunc(slices.Clone(formatting), isMarker), "+"), tag(e.name, e.attrs, "")})
				// The mark of a comment can be outside a link or inside it.
				walk(e, slices.DeleteFunc(slices.Clone(formatting), func(f string) bool { return !isMarker(f) || isBlock(e) }))
				flush()
				out = append(out, piece{"close", "", e.name})
			}
		}
	}
	walk(root, nil)
	flush()
	return out
}

func isMarker(format string) bool { return strings.HasPrefix(format, "<"+markerElement) }

// piece is a text, or where an element opens or closes.
type piece struct{ kind, format, text string }

// mostFormatting is how many bytes of formatting a document may repeat.
const mostFormatting = 20 << 20

// tooMuchFormatting says whether a document would be far larger than its page.
// Each piece of text in a document has all the formatting around it, so a long
// style around a million line breaks would be there a million times.
func tooMuchFormatting(root *element) bool {
	total := 0
	var walk func(e *element, around int) bool
	walk = func(e *element, around int) bool {
		if formats[e.name] || e.name == markerElement || e.name == "a" || e.name == "ac:link" {
			around += len(e.name) + 30
			for name, value := range e.attrs {
				around += len(name) + len(value)
			}
			if e.name == "ac:link" { // where it leads is repeated too
				for _, c := range e.children {
					if strings.HasPrefix(c.name, "ri:") {
						around += len(c.source)
					}
				}
			}
		} else if e.name != "" && isBlock(e) {
			around = 0
		}
		if len(e.children) == 0 {
			total += around
		}
		for _, c := range e.children {
			if total > mostFormatting || walk(c, around) {
				return true
			}
		}
		return total > mostFormatting
	}
	return walk(root, 0)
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

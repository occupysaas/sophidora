package storageformat

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Node is a part of a document, shaped as in Gidora: {type, text, attrs, marks, content}.
//
// These types are Sophidora's own:
//   - macro and inlineMacro: any macro, known or not. How it is shown depends on its name.
//   - storage and inlineStorage: anything else we don't know, as it was written.
//   - paragraph with bare: text that had no paragraph around it.
type Node struct {
	Type    string         `json:"type"`
	Text    string         `json:"text,omitempty"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Content []*Node        `json:"content,omitempty"`
}

// Mark is formatting or a link on a piece of text.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// resource names a page, file or address that a link or picture leads to.
type resource struct {
	Name  string            `json:"name"`
	Attrs map[string]string `json:"attrs,omitempty"`
	In    *resource         `json:"in,omitempty"`
}

// parameter has a Value, or Source if it holds elements.
type parameter struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source,omitempty"`
	// Default is for the element that older pages use for the parameter without a name.
	Default bool `json:"default,omitempty"`
}

// Whole keeps a page as it was written, without looking inside.
func Whole(source string) *Node {
	return &Node{Type: "doc", Content: []*Node{raw("storage", &element{name: "page", source: source})}}
}

// ToDoc turns storage format into a document. Whatever it can't express, it
// keeps as it was written, so nothing is lost.
func ToDoc(source string) *Node {
	doc := &Node{Type: "doc"}
	root, err := parse(source)
	if err != nil || tooMuchFormatting(root) {
		return Whole(source)
	}
	doc.Content = blockNodes(root)
	if Same(source, ToStorage(doc)) {
		return doc
	}
	// Some block comes back different. Keep that one as it was written.
	doc.Content = nil
	for _, group := range topGroups(root) {
		part := &element{name: "root", children: group, block: isBlock(group[0])}
		var written strings.Builder
		for _, e := range group {
			if e.name == "" {
				written.WriteString(escape(e.text))
			} else {
				written.WriteString(e.source)
			}
		}
		nodes := blockNodes(part)
		if !Same(written.String(), ToStorage(&Node{Type: "doc", Content: nodes})) {
			nodes = []*Node{raw("storage", &element{name: group[0].name, source: written.String()})}
		}
		doc.Content = append(doc.Content, nodes...)
	}
	return doc
}

// topGroups splits children into blocks, and runs of text between them.
func topGroups(parent *element) [][]*element {
	var groups [][]*element
	inRun := false
	for _, e := range parent.children {
		switch {
		case between(parent, e):
			inRun = inRun && !structure[parent.name]
		case isBlock(e):
			groups, inRun = append(groups, []*element{e}), false
		case inRun:
			groups[len(groups)-1] = append(groups[len(groups)-1], e)
		default:
			groups, inRun = append(groups, []*element{e}), true
		}
	}
	return groups
}

func raw(kind string, e *element) *Node {
	return &Node{Type: kind, Attrs: map[string]any{"name": e.name, "source": e.source}}
}

// blockNodes reads what is inside a page, cell, list item, panel and so on.
func blockNodes(parent *element) []*Node {
	var nodes []*Node
	for _, group := range topGroups(parent) {
		if isBlock(group[0]) {
			nodes = append(nodes, blockNode(group[0]))
		} else {
			nodes = append(nodes, &Node{Type: "paragraph", Attrs: map[string]any{"bare": true}, Content: inlineNodes(&element{children: group}, nil)})
		}
	}
	return nodes
}

// with separates the attributes that a type of node uses from the rest, which are kept.
func with(e *element, own map[string]string) map[string]any {
	attrs, rest := map[string]any{}, map[string]string{}
	for k, v := range e.attrs {
		if name, ok := own[k]; ok {
			attrs[name] = v
		} else {
			rest[k] = v
		}
	}
	if len(rest) > 0 {
		attrs["storage"] = rest
	}
	return attrs
}

func blockNode(e *element) *Node {
	switch e.name {
	case "p":
		return &Node{Type: "paragraph", Attrs: with(e, nil), Content: inlineNodes(e, nil)}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		attrs := with(e, nil)
		attrs["level"] = int(e.name[1] - '0')
		return &Node{Type: "heading", Attrs: attrs, Content: inlineNodes(e, nil)}
	case "hr":
		return &Node{Type: "rule", Attrs: with(e, nil)}
	case "blockquote":
		return &Node{Type: "blockquote", Attrs: with(e, nil), Content: atLeastOne(blockNodes(e))}
	case "ul", "ol":
		kind := map[string]string{"ul": "bulletList", "ol": "orderedList"}[e.name]
		return container(e, kind, nil, "li", func(li *element) *Node {
			return &Node{Type: "listItem", Attrs: with(li, nil), Content: atLeastOne(blockNodes(li))}
		})
	case "table":
		return table(e)
	case "ac:layout":
		return container(e, "layout", nil, "ac:layout-section", func(s *element) *Node {
			return container(s, "layoutSection", map[string]string{"ac:type": "columns"}, "ac:layout-cell", func(c *element) *Node {
				return &Node{Type: "layoutColumn", Attrs: with(c, nil), Content: atLeastOne(blockNodes(c))}
			})
		})
	case "ac:task-list":
		return container(e, "taskList", nil, "ac:task", task)
	case "ac:structured-macro", "ac:macro":
		return macro(e, false)
	}
	return raw("storage", e)
}

// container reads an element whose children all have one name. Otherwise it keeps the element as written.
func container(e *element, kind string, own map[string]string, child string, read func(*element) *Node) *Node {
	node := &Node{Type: kind, Attrs: with(e, own)}
	for _, c := range e.children {
		if between(e, c) {
			continue
		}
		if c.name != child {
			return raw("storage", e)
		}
		n := read(c)
		if n.Type == "storage" {
			return raw("storage", e)
		}
		node.Content = append(node.Content, n)
	}
	return node
}

// cellAttrs has the spans as numbers, which the editor needs.
func cellAttrs(e *element) map[string]any {
	attrs := with(e, nil)
	rest := maps.Clone(e.attrs)
	for _, name := range []string{"colspan", "rowspan"} {
		if n, err := strconv.Atoi(rest[name]); err == nil && n > 0 && strconv.Itoa(n) == rest[name] {
			attrs[name] = n
			delete(rest, name)
		}
	}
	delete(attrs, "storage")
	if len(rest) > 0 {
		attrs["storage"] = rest
	}
	return attrs
}

// atLeastOne gives the editor a line to type in where there was nothing.
func atLeastOne(nodes []*Node) []*Node {
	if len(nodes) == 0 {
		return []*Node{{Type: "paragraph", Attrs: map[string]any{"bare": true}}}
	}
	return nodes
}

func table(e *element) *Node {
	var body *element
	columns := ""
	for _, c := range e.children {
		switch {
		case between(e, c):
		case c.name == "colgroup" && columns == "" && body == nil:
			columns = c.source
		case c.name == "tbody" && body == nil:
			body = c
		default:
			return raw("storage", e)
		}
	}
	if body == nil || len(body.attrs) > 0 {
		return raw("storage", e)
	}
	rows := container(body, "table", nil, "tr", func(tr *element) *Node {
		row := &Node{Type: "tableRow", Attrs: with(tr, nil)}
		for _, c := range tr.children {
			kind := map[string]string{"td": "tableCell", "th": "tableHeader"}[c.name]
			if between(tr, c) {
				continue
			}
			if kind == "" {
				return raw("storage", tr)
			}
			row.Content = append(row.Content, &Node{Type: kind, Attrs: cellAttrs(c), Content: atLeastOne(blockNodes(c))})
		}
		return row
	})
	if rows.Type != "table" {
		return raw("storage", e)
	}
	rows.Attrs = with(e, nil)
	if columns != "" {
		rows.Attrs["columns"] = columns
	}
	return rows
}

func task(e *element) *Node {
	node := &Node{Type: "taskItem", Attrs: with(e, nil)}
	for _, c := range e.children {
		switch {
		case between(e, c):
		case c.name == "ac:task-id":
			node.Attrs["id"] = plain(c)
		case c.name == "ac:task-status":
			node.Attrs["status"] = plain(c)
		case c.name == "ac:task-body":
			node.Content = blockNodes(c)
		default:
			return raw("storage", e)
		}
	}
	return node
}

func plain(e *element) string {
	var b strings.Builder
	for _, c := range e.children {
		b.WriteString(c.text)
	}
	return b.String()
}

func onlyText(e *element) bool {
	return !slices.ContainsFunc(e.children, func(c *element) bool { return c.name != "" })
}

func inside(e *element) string {
	var b strings.Builder
	for _, c := range e.children {
		if c.name == "" {
			b.WriteString(escape(c.text))
		} else {
			b.WriteString(c.source)
		}
	}
	return b.String()
}

// macro reads any macro. Its name and parameters stay as they are, a rich body
// becomes content that can be read, searched and edited, and code becomes a code block.
func macro(e *element, inline bool) *Node {
	kind, rawKind := "macro", "storage"
	if inline {
		kind, rawKind = "inlineMacro", "inlineStorage"
	}
	attrs := with(e, map[string]string{"ac:name": "name"})
	if e.name == "ac:macro" {
		attrs["old"] = true
	}
	node := &Node{Type: kind, Attrs: attrs}
	var parameters []parameter
	code := !inline && e.name == "ac:structured-macro" && e.attrs["ac:name"] == "code"
	for _, c := range e.children {
		switch {
		case between(e, c):
		case c.name == "ac:parameter" || c.name == "ac:default-parameter":
			p := parameter{Name: c.attrs["ac:name"], Default: c.name == "ac:default-parameter"}
			if onlyText(c) {
				p.Value = plain(c)
			} else {
				p.Source = inside(c)
			}
			if code && p.Name == "language" && p.Source == "" {
				attrs["language"] = p.Value
				continue
			}
			parameters = append(parameters, p)
		case c.name == "ac:rich-text-body" && !inline && !code:
			node.Content = blockNodes(c)
			attrs["rich"] = true
		case c.name == "ac:plain-text-body" && onlyText(c):
			if code {
				if text := plain(c); text != "" {
					node.Content = []*Node{{Type: "text", Text: text}}
				}
			} else {
				attrs["body"] = plain(c)
			}
		default:
			return raw(rawKind, e)
		}
	}
	if len(parameters) > 0 {
		attrs["parameters"] = parameters
	}
	if code {
		node.Type = "codeBlock"
		delete(attrs, "name")
	}
	return node
}

var markOf = map[string]Mark{
	"strong": {Type: "strong"}, "em": {Type: "em"}, "u": {Type: "underline"}, "code": {Type: "code"},
	"sub": {Type: "subsup", Attrs: map[string]any{"type": "sub"}}, "sup": {Type: "subsup", Attrs: map[string]any{"type": "sup"}},
}

func inlineNodes(parent *element, marks []Mark) []*Node {
	var nodes []*Node
	for _, e := range parent.children {
		add := func(n *Node) { n.Marks = marks; nodes = append(nodes, n) }
		switch {
		case e.name == "":
			add(&Node{Type: "text", Text: e.text})
		case formats[e.name]:
			m, ok := markOf[e.name]
			if !ok || len(e.attrs) > 0 {
				m = Mark{Type: "format", Attrs: map[string]any{"name": e.name, "storage": e.attrs}}
			}
			nodes = append(nodes, inlineNodes(e, append(slices.Clone(marks), m))...)
		case e.name == markerElement && len(e.attrs) == 1 && e.attrs["ac:ref"] != "" && len(e.children) > 0:
			nodes = append(nodes, inlineNodes(e, append(slices.Clone(marks), commentMark(e.attrs["ac:ref"])))...)
		case e.name == "br" && len(e.attrs) == 0:
			add(&Node{Type: "hardBreak"})
		case e.name == "a":
			m := Mark{Type: "link", Attrs: with(e, map[string]string{"href": "href"})}
			nodes = append(nodes, inlineNodes(e, append(slices.Clone(marks), m))...)
		case e.name == "ac:link":
			nodes = append(nodes, link(e, marks)...)
		case e.name == "ac:image":
			if r, rest := target(e); r != nil && len(rest) == 0 {
				attrs := with(e, map[string]string{"ac:alt": "alt"})
				attrs["resource"] = r
				add(&Node{Type: "image", Attrs: attrs})
			} else {
				add(raw("inlineStorage", e))
			}
		case e.name == "ac:emoticon" && len(e.children) == 0:
			add(&Node{Type: "emoji", Attrs: with(e, map[string]string{"ac:name": "name"})})
		case isMacro(e):
			add(macro(e, true))
		default:
			add(raw("inlineStorage", e))
		}
	}
	return nodes
}

// target finds the resource in a link or picture, and returns what else is there.
func target(e *element) (*resource, []*element) {
	var found *resource
	var rest []*element
	for _, c := range e.children {
		if between(e, c) {
			continue
		}
		if found != nil || !strings.HasPrefix(c.name, "ri:") {
			rest = append(rest, c)
			continue
		}
		in, more := target(c)
		if len(more) > 0 {
			rest = append(rest, c)
			continue
		}
		found = &resource{Name: c.name, Attrs: c.attrs, In: in}
	}
	return found, rest
}

// link turns a link with a text into a mark on that text, which can then be
// edited. Without one, its text comes from where it leads.
func link(e *element, marks []Mark) []*Node {
	r, rest := target(e)
	attrs := with(e, map[string]string{"ac:anchor": "anchor"})
	if r != nil {
		attrs["resource"] = r
	}
	switch {
	case len(rest) == 0:
		return []*Node{{Type: "resourceLink", Attrs: attrs, Marks: marks}}
	case len(rest) == 1 && (rest[0].name == "ac:plain-text-link-body" && onlyText(rest[0]) || rest[0].name == "ac:link-body") && len(rest[0].children) > 0:
		attrs["body"] = strings.TrimPrefix(rest[0].name, "ac:")
		return inlineNodes(rest[0], append(slices.Clone(marks), Mark{Type: "resourceLink", Attrs: attrs}))
	}
	n := raw("inlineStorage", e)
	n.Marks = marks
	return []*Node{n}
}

// ToStorage turns a document into storage format.
func ToStorage(doc *Node) string { return writeAll(doc.Content) }

func writeAll(nodes []*Node) string {
	var b strings.Builder
	for _, n := range nodes {
		b.WriteString(write(n))
	}
	return b.String()
}

// get reads an attribute, whether it was set here or came from JSON.
func get[T any](attrs map[string]any, name string) (value T) {
	v, ok := attrs[name]
	if !ok {
		return value
	}
	if same, ok := v.(T); ok {
		return same
	}
	text, err := json.Marshal(v)
	if err == nil {
		_ = json.Unmarshal(text, &value)
	}
	return value
}

func storageAttrs(attrs map[string]any, own map[string]string) map[string]string {
	all := maps.Clone(get[map[string]string](attrs, "storage"))
	if all == nil {
		all = map[string]string{}
	}
	for theirs, ours := range own {
		if v, ok := attrs[ours].(string); ok {
			all[theirs] = v
		}
	}
	return all
}

func write(n *Node) string {
	attrs := storageAttrs(n.Attrs, nil)
	switch n.Type {
	case "storage":
		return get[string](n.Attrs, "source")
	case "paragraph":
		if get[bool](n.Attrs, "bare") {
			return writeInline(n.Content)
		}
		return tag("p", attrs, writeInline(n.Content))
	case "heading":
		return tag("h"+strconv.Itoa(get[int](n.Attrs, "level")), attrs, writeInline(n.Content))
	case "rule":
		return tag("hr", attrs, "")
	case "blockquote":
		return tag("blockquote", attrs, writeAll(n.Content))
	case "bulletList":
		return tag("ul", attrs, writeAll(n.Content))
	case "orderedList":
		return tag("ol", attrs, writeAll(n.Content))
	case "listItem":
		return tag("li", attrs, writeAll(n.Content))
	case "table":
		return tag("table", attrs, get[string](n.Attrs, "columns")+tag("tbody", nil, writeAll(n.Content)))
	case "tableRow":
		return tag("tr", attrs, writeAll(n.Content))
	case "tableCell", "tableHeader":
		name := map[string]string{"tableCell": "td", "tableHeader": "th"}[n.Type]
		for _, span := range []string{"colspan", "rowspan"} {
			if count := get[int](n.Attrs, span); count > 0 {
				attrs[span] = strconv.Itoa(count)
			}
		}
		return tag(name, attrs, writeAll(n.Content))
	case "layout":
		return tag("ac:layout", attrs, writeAll(n.Content))
	case "layoutSection":
		return tag("ac:layout-section", storageAttrs(n.Attrs, map[string]string{"ac:type": "columns"}), writeAll(n.Content))
	case "layoutColumn":
		return tag("ac:layout-cell", attrs, writeAll(n.Content))
	case "taskList":
		return tag("ac:task-list", attrs, writeAll(n.Content))
	case "taskItem":
		inner := ""
		for _, name := range []string{"id", "status"} {
			if v, ok := n.Attrs[name].(string); ok {
				inner += tag("ac:task-"+name, nil, escape(v))
			}
		}
		return tag("ac:task", attrs, inner+tag("ac:task-body", nil, writeAll(n.Content)))
	case "macro":
		body := ""
		if get[bool](n.Attrs, "rich") {
			body = tag("ac:rich-text-body", nil, writeAll(n.Content))
		}
		return writeMacro(n, get[string](n.Attrs, "name"), body)
	case "codeBlock":
		text := ""
		for _, c := range n.Content {
			text += c.Text
		}
		return writeMacro(n, "code", tag("ac:plain-text-body", nil, cdata(text)))
	}
	return ""
}

func writeMacro(n *Node, name, body string) string {
	element := "ac:structured-macro"
	if get[bool](n.Attrs, "old") {
		element = "ac:macro"
	}
	attrs := storageAttrs(n.Attrs, nil)
	attrs["ac:name"] = name
	parameters := get[[]parameter](n.Attrs, "parameters")
	if language, ok := n.Attrs["language"].(string); ok {
		parameters = append([]parameter{{Name: "language", Value: language}}, parameters...)
	}
	inner := ""
	for _, p := range parameters {
		value := escape(p.Value)
		if p.Source != "" {
			value = p.Source
		}
		if p.Default {
			inner += tag("ac:default-parameter", nil, value)
		} else {
			inner += tag("ac:parameter", map[string]string{"ac:name": p.Name}, value)
		}
	}
	if text, ok := n.Attrs["body"].(string); ok {
		body = tag("ac:plain-text-body", nil, cdata(text))
	}
	return tag(element, attrs, inner+body)
}

func writeInline(nodes []*Node) string {
	var b strings.Builder
	for i := 0; i < len(nodes); {
		// A link goes around everything that has it, so that it stays one link.
		at := slices.IndexFunc(nodes[i].Marks, isLink)
		if at < 0 {
			b.WriteString(formatted(nodes[i]))
			i++
			continue
		}
		m := nodes[i].Marks[at]
		plainText := m.Attrs["body"] == "plain-text-link-body"
		for j := i; plainText && j < len(nodes) && slices.ContainsFunc(nodes[j].Marks, func(o Mark) bool { return equal(o, m) }); j++ {
			// Only the other kind of body can hold the mark of a comment.
			plainText = !slices.ContainsFunc(nodes[j].Marks, func(o Mark) bool { return refOf(o) != "" })
		}
		inner := ""
		for ; i < len(nodes); i++ {
			next := slices.IndexFunc(nodes[i].Marks, isLink)
			if next < 0 || !equal(nodes[i].Marks[next], m) {
				break
			}
			part := *nodes[i]
			part.Marks = slices.Delete(slices.Clone(part.Marks), next, next+1)
			if plainText {
				inner += part.Text
			} else {
				inner += formatted(&part)
			}
		}
		if m.Type == "link" {
			b.WriteString(tag("a", storageAttrs(m.Attrs, map[string]string{"href": "href"}), inner))
			continue
		}
		body := "ac:" + get[string](m.Attrs, "body")
		if plainText {
			inner = cdata(inner)
		} else {
			body = "ac:link-body"
		}
		b.WriteString(writeLink(m.Attrs, tag(body, nil, inner)))
	}
	return b.String()
}

func isLink(m Mark) bool { return m.Type == "link" || m.Type == "resourceLink" }

func equal(a, b Mark) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func writeResource(r *resource) string {
	if r == nil || r.Name == "" {
		return ""
	}
	return tag(r.Name, r.Attrs, writeResource(r.In))
}

func writeLink(attrs map[string]any, body string) string {
	return tag("ac:link", storageAttrs(attrs, map[string]string{"ac:anchor": "anchor"}), writeResource(get[*resource](attrs, "resource"))+body)
}

func formatted(n *Node) string {
	out := inlineNode(n)
	for _, m := range slices.Backward(n.Marks) {
		name, attrs := "", map[string]string(nil)
		switch m.Type {
		case "strong", "em", "code":
			name = m.Type
		case "underline":
			name = "u"
		case "subsup":
			name = get[string](m.Attrs, "type")
		case "format":
			name, attrs = get[string](m.Attrs, "name"), get[map[string]string](m.Attrs, "storage")
		case "comment":
			name, attrs = markerElement, map[string]string{"ac:ref": refOf(m)}
		}
		if name != "" {
			out = tag(name, attrs, out)
		}
	}
	return out
}

func inlineNode(n *Node) string {
	switch n.Type {
	case "text":
		return escape(n.Text)
	case "hardBreak":
		return "<br/>"
	case "inlineStorage":
		return get[string](n.Attrs, "source")
	case "resourceLink":
		return writeLink(n.Attrs, "")
	case "image":
		return tag("ac:image", storageAttrs(n.Attrs, map[string]string{"ac:alt": "alt"}), writeResource(get[*resource](n.Attrs, "resource")))
	case "emoji":
		return tag("ac:emoticon", storageAttrs(n.Attrs, map[string]string{"ac:name": "name"}), "")
	case "inlineMacro":
		return writeMacro(n, get[string](n.Attrs, "name"), "")
	}
	return ""
}

// Check says what is wrong with a document that an editor sent, or nothing. A
// program that asks for storage format must always get something it can read.
func Check(doc *Node) error {
	if doc == nil || doc.Type != "doc" {
		return errors.New("it has to start with a node of type doc")
	}
	var walk func(n *Node, depth int) error
	walk = func(n *Node, depth int) error {
		if n == nil {
			return errors.New("a node is null")
		}
		if depth > maxDepth {
			return errors.New("it is nested too deeply")
		}
		if depth > 0 && !known[n.Type] {
			return fmt.Errorf("there is no node type %q", n.Type)
		}
		if level := get[int](n.Attrs, "level"); n.Type == "heading" && (level < 1 || level > 6) {
			return errors.New("a heading has a level from 1 to 6")
		}
		for _, m := range n.Marks {
			if !knownMark(m) {
				return fmt.Errorf("there is no such formatting as %q", m.Type)
			}
		}
		for _, c := range n.Content {
			if err := walk(c, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(doc, 0); err != nil {
		return err
	}
	// A page that couldn't be read is stored whole. It may stay that way.
	if len(doc.Content) == 1 && doc.Content[0].Type == "storage" && doc.Content[0].Attrs["name"] == "page" {
		return nil
	}
	if _, err := parse(ToStorage(doc)); err != nil {
		return fmt.Errorf("it can't be written in storage format: %w", err)
	}
	return nil
}

// knownMark says whether formatted and writeInline would write a mark.
func knownMark(m Mark) bool {
	switch m.Type {
	case "strong", "em", "code", "underline", "link":
		return true
	case "resourceLink":
		body := get[string](m.Attrs, "body")
		return body == "link-body" || body == "plain-text-link-body"
	case "subsup":
		kind := get[string](m.Attrs, "type")
		return kind == "sub" || kind == "sup"
	case "comment":
		return refOf(m) != ""
	case "format":
		return formats[get[string](m.Attrs, "name")]
	}
	return false
}

// known has the types that write or inlineNode write.
var known = map[string]bool{"paragraph": true, "heading": true, "rule": true, "blockquote": true, "bulletList": true, "orderedList": true, "listItem": true,
	"table": true, "tableRow": true, "tableCell": true, "tableHeader": true, "layout": true, "layoutSection": true, "layoutColumn": true,
	"taskList": true, "taskItem": true, "macro": true, "codeBlock": true, "storage": true,
	"text": true, "hardBreak": true, "inlineStorage": true, "resourceLink": true, "image": true, "emoji": true, "inlineMacro": true}

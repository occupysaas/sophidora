package storageformat

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// The text that a comment is about has a mark of type comment, with the comment's
// ref. In storage format it is Confluence's ac:inline-comment-marker. Since the
// mark is part of the text, it moves with it.

const markerElement = "ac:inline-comment-marker"

func commentMark(ref string) Mark {
	return Mark{Type: "comment", Attrs: map[string]any{"ref": ref}}
}

func refOf(m Mark) string {
	if m.Type != "comment" {
		return ""
	}
	return get[string](m.Attrs, "ref")
}

// lines calls do with each paragraph and heading. Code can't have marks.
func lines(n *Node, do func(line *Node)) {
	if n.Type == "paragraph" || n.Type == "heading" {
		do(n)
		return
	}
	for _, c := range n.Content {
		lines(c, do)
	}
}

// textOf is the text of a line. Whatever has no text of its own is one character,
// so that no text is found across it.
func textOf(line *Node) string {
	var b strings.Builder
	for _, n := range line.Content {
		b.WriteString(textIn(n))
	}
	return b.String()
}

func textIn(n *Node) string {
	switch n.Type {
	case "text":
		return n.Text
	case "hardBreak":
		return "\n"
	}
	return "\ufffc"
}

// find returns where text is in s, also where it overlaps itself.
func find(s, text string) []int {
	var found []int
	for from := 0; text != ""; {
		at := strings.Index(s[from:], text)
		if at < 0 {
			break
		}
		found = append(found, from+at)
		_, size := utf8.DecodeRuneInString(s[from+at:])
		from += at + size
	}
	return found
}

// MarkText puts the mark of a comment on text, where it is for the time number
// index of count. It changes nothing and returns false if text isn't there count times.
func MarkText(doc *Node, ref, text string, index, count int) bool {
	type place struct {
		line *Node
		at   int
	}
	var places []place
	lines(doc, func(line *Node) {
		for _, at := range find(textOf(line), text) {
			places = append(places, place{line, at})
		}
	})
	if len(places) != count || index < 0 || index >= count {
		return false
	}
	markLine(places[index].line, ref, places[index].at, places[index].at+len(text))
	return true
}

func markLine(line *Node, ref string, from, to int) {
	var out []*Node
	at := 0
	for _, n := range line.Content {
		size := len(textIn(n))
		start, end := max(from-at, 0), min(to-at, size)
		at += size
		if start >= end {
			out = append(out, n)
			continue
		}
		part := func(text string, marked bool) {
			if n.Type == "text" && text == "" {
				return
			}
			c := *n
			if n.Type == "text" {
				c.Text = text
			}
			if marked {
				c.Marks = append(slices.Clone(n.Marks), commentMark(ref))
			}
			out = append(out, &c)
		}
		if n.Type != "text" {
			part("", true)
			continue
		}
		part(n.Text[:start], false)
		part(n.Text[start:end], true)
		part(n.Text[end:], false)
	}
	line.Content = out
}

// Marked returns the refs of the comments whose text is in a document.
func Marked(doc *Node) map[string]bool {
	found := map[string]bool{}
	var walk func(*Node)
	walk = func(n *Node) {
		for _, m := range n.Marks {
			if ref := refOf(m); ref != "" {
				found[ref] = true
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(doc)
	return found
}

// Unmark removes the marks of a comment.
func Unmark(doc *Node, ref string) {
	doc.Marks = slices.DeleteFunc(slices.Clone(doc.Marks), func(m Mark) bool { return refOf(m) == ref })
	for _, c := range doc.Content {
		Unmark(c, ref)
	}
}

// KeepMarks puts the marks of these comments from one version of a page into the
// next, if they aren't there. A draft from before the comment has none, and neither
// has a page from a program that doesn't know them. The text has to be in the same
// line, or be there only once. Otherwise it is gone, and so is the mark.
func KeepMarks(before, after *Node, refs []string) {
	there := Marked(after)
	var old, now []*Node
	lines(before, func(line *Node) { old = append(old, line) })
	lines(after, func(line *Node) { now = append(now, line) })
	texts := make([]string, len(now))
	for i, line := range now {
		texts[i] = textOf(line)
	}
	for _, ref := range refs {
		if there[ref] {
			continue
		}
		for _, line := range old {
			from, to := span(line, ref)
			if from < 0 {
				continue
			}
			whole := textOf(line)
			text := whole[from:to]
			// The nth line with this text, if there are several.
			nth := 0
			for _, other := range old {
				if other == line {
					break
				}
				if textOf(other) == whole {
					nth++
				}
			}
			var same []int
			for i, t := range texts {
				if t == whole {
					same = append(same, i)
				}
			}
			if len(same) > 0 {
				markLine(now[same[min(nth, len(same)-1)]], ref, from, to)
				continue
			}
			var only []int
			at := 0
			for i, t := range texts {
				for _, found := range find(t, text) {
					only, at = append(only, i), found
				}
			}
			if len(only) == 1 {
				markLine(now[only[0]], ref, at, at+len(text))
			}
		}
	}
}

// span is where a line has the mark of a comment, or -1.
func span(line *Node, ref string) (from, to int) {
	from = -1
	at := 0
	for _, n := range line.Content {
		size := len(textIn(n))
		if slices.ContainsFunc(n.Marks, func(m Mark) bool { return refOf(m) == ref }) {
			if from < 0 {
				from = at
			}
			to = at + size
		}
		at += size
	}
	return from, to
}

// Empty says whether a document has nothing to see in it.
func Empty(doc *Node) bool {
	switch doc.Type {
	case "text":
		return strings.TrimSpace(doc.Text) == ""
	case "doc", "paragraph", "heading", "hardBreak", "blockquote", "codeBlock", "bulletList", "orderedList", "listItem", "taskList", "taskItem", "layout", "layoutSection", "layoutColumn":
		return !slices.ContainsFunc(doc.Content, func(n *Node) bool { return !Empty(n) })
	}
	return false
}

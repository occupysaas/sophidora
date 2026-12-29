package confluence

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/occupysaas/sophidora/internal/storageformat"
)

// maxPage is the most that a page of Sophidora can have.
const maxPage = 5 << 20

// Report writes what is in an export, and what of it Sophidora can't take over.
// It reads the newest version of every page as an import would. An import can follow.
func (e *Export) Report(w io.Writer) error {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	count := func(n int, what string) { line("  %7d  %s", n, what) }

	kind, from := "space", "Confluence Server or Data Center"
	if e.Site {
		kind = "site"
	}
	if e.Cloud {
		from = "Confluence Cloud"
	}
	line("Export of a %s from %s", kind, from)
	if e.Made != "" {
		line("Made: %q", e.Made)
	}

	var pages, old, files, fileVersions, comments, restricted, permissions, posts int
	macros, unknown := map[string]int{}, map[string]int{}
	people := map[string]bool{}
	for _, s := range e.Spaces {
		posts += s.Posts
		permissions += len(s.Permissions)
		for _, p := range s.Pages {
			pages++
			old += len(p.Versions) - 1
			files += len(p.Files)
			comments += len(p.Comments)
			if len(p.Restrictions) > 0 {
				restricted++
			}
			for _, f := range p.Files {
				fileVersions += len(f.Versions) - 1
			}
			for _, v := range p.Versions {
				people[v.Author] = true
			}
			if err := e.look(p, macros, unknown); err != nil {
				return err
			}
		}
	}
	e.sortNotes()
	line("\nIn the export")
	for _, s := range e.Spaces {
		state := ""
		if s.Archived {
			state = ", archived"
		}
		count(len(s.Pages), fmt.Sprintf("pages in %q (%s%s)", s.Name, s.Key, state))
	}
	count(old, "old versions of these pages")
	count(files, fmt.Sprintf("files, and %d old versions of them", fileVersions))
	count(comments, "comments")
	count(permissions, "permissions of spaces")
	count(restricted, "pages that only some people may see or edit")
	delete(people, "")
	unnamed := 0
	for key := range people {
		if e.People[key] == nil || e.People[key].Email == "" {
			unnamed++
		}
	}
	count(len(people), fmt.Sprintf("people who wrote pages, %d of them without an email address", unnamed))

	table := func(title string, counts map[string]int) {
		if len(counts) == 0 {
			return
		}
		line("\n%s", title)
		names := slices.SortedFunc(keys(counts), func(a, b string) int { return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b)) })
		for _, name := range names {
			count(counts[name], fmt.Sprintf("%q", name))
		}
	}
	table("Macros on these pages. All are kept, with their settings and text. Only \"code\" has its own look so far.", macros)
	table("Other content that Sophidora doesn't know. It is kept as it was written, and shown as a placeholder.", unknown)

	others := e.Others
	if posts > 0 {
		others["BlogPost"] += posts
	}
	table("Not read, by the name that Confluence uses", others)

	if e.Fixed > 0 {
		e.Notes = append(e.Notes, &Note{Text: "Broken characters, which were removed or replaced.", Count: e.Fixed})
		e.Fixed = 0
	}
	e.writeNotes(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

func (e *Export) writeNotes(b *strings.Builder) {
	if len(e.Notes) == 0 {
		return
	}
	e.sortNotes()
	b.WriteString("\nWorth a look\n")
	for _, n := range e.Notes {
		fmt.Fprintf(b, "  %7d  %s\n", n.Count, n.Text)
		for _, example := range n.Examples {
			fmt.Fprintf(b, "             %q\n", example)
		}
	}
}

// look reads the text of a page as an import would.
func (e *Export) look(p *Page, macros, unknown map[string]int) error {
	text := p.Newest().Text
	switch {
	case text == nil:
		e.note("Pages without a text. They arrive empty.", p.Title)
		return nil
	case text.Kind != StorageFormat && text.Size > 0:
		e.note("Pages in the old wiki markup. They arrive as plain text.", p.Title)
		return nil
	case text.Size > maxPage:
		e.note("Pages with more than 5 MB of text. They are kept whole, but can't be edited in the app.", p.Title)
		return nil
	}
	source, err := e.Read(text)
	if err != nil {
		return err
	}
	var walk func(nodes []*storageformat.Node)
	walk = func(nodes []*storageformat.Node) {
		for _, n := range nodes {
			name, _ := n.Attrs["name"].(string)
			switch n.Type {
			case "macro", "inlineMacro":
				macros[name]++
			case "codeBlock":
				macros["code"]++
			case "storage", "inlineStorage":
				unknown[name]++
			}
			walk(n.Content)
		}
	}
	doc := storageformat.ToDoc(source)
	if len(doc.Content) == 1 && doc.Content[0].Type == "storage" && doc.Content[0].Attrs["name"] == "page" {
		e.note("Pages that can't be read. They are kept whole, but can't be edited in the app.", p.Title)
		return nil
	}
	walk(doc.Content)
	return nil
}

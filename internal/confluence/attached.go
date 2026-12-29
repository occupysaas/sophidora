package confluence

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"time"

	"github.com/occupysaas/sophidora/internal/attachments"
)

// What is on a page besides its text: files and comments.

const (
	filesGone   = "Files that aren't in the export, although it lists them. Pages show their name instead."
	filesOlder  = "Files whose newest version isn't in the export. An older one takes its place."
	filesBroken = "Versions of files that can't be read from the export. They are left out."
	filesNamed  = "Files that got another name, because theirs was taken or can't be used here. Pages that show them don't find them."
)

// files stores the files of a page with their versions. One that is missing or
// broken doesn't stop the import: the rest of the space is worth having.
func (im *importer) files(ctx context.Context, page int64, p *Page) error {
	taken := map[string]bool{}
	for _, f := range p.Files {
		versions := f.Versions
		if keep := im.options.Versions; keep > 0 {
			versions = versions[max(0, len(versions)-keep):]
		}
		type stored struct {
			file            int64
			number          int
			author, message string
			created         time.Time
		}
		var all []stored
		number, date := 0, im.now
		for _, v := range versions {
			number++
			if v.Number > number && v.Number < 1<<30 {
				number = v.Number
			}
			if date = im.date(v.Created, date); v.Path == "" {
				continue
			}
			id, err := im.file(ctx, v)
			if err != nil {
				return err
			}
			if id == 0 {
				im.note(filesBroken, fmt.Sprintf("%s, version %d", v.Title, number))
				continue
			}
			author, err := im.account(ctx, v.Author)
			if err != nil {
				return err
			}
			all = append(all, stored{id, number, author, cut(v.Message, maxMessage), date})
		}
		title := versions[len(versions)-1].Title
		if len(all) == 0 {
			im.note(filesGone, title)
			continue
		}
		last := all[len(all)-1]
		if last.number != number {
			im.note(filesOlder, title)
		}
		name := attachments.CleanName(title)
		for n := 2; taken[name]; n++ {
			end := path.Ext(attachments.CleanName(title))
			more := fmt.Sprintf(" (%d)", n)
			name = cut(strings.TrimSuffix(attachments.CleanName(title), end), max(1, 255-len(more)-len([]rune(end)))) + more + end
			name = attachments.CleanName(name)
		}
		taken[name] = true
		if name != title {
			im.note(filesNamed, name)
		}
		var id int64
		err := im.tx.QueryRow(ctx, "INSERT INTO attachments (page_id, title, version, created_at, modified_at) VALUES ($1, $2, $3, $4, $5) RETURNING id",
			page, name, last.number, all[0].created, last.created).Scan(&id)
		if err != nil {
			return err
		}
		for _, v := range all {
			im.batch.Queue("INSERT INTO attachment_versions (attachment_id, number, file_id, author_id, created_at, comment) VALUES ($1, $2, $3, $4, $5, $6)", id, v.number, v.file, v.author, v.created, v.message)
			im.batch.Queue("UPDATE stored_files SET unused_since = NULL WHERE id = $1", v.file)
		}
		im.filesWritten++
	}
	return nil
}

// file stores what is in a file of the export. It returns 0 if that is broken.
func (im *importer) file(ctx context.Context, v FileVersion) (int64, error) {
	src, err := im.OpenFile(v.Path)
	if err != nil {
		return 0, nil
	}
	defer func() { _ = src.Close() }()
	// The limit of the server is for uploads. Whoever imports has the files already.
	id, err := attachments.Save(ctx, im.tx, src, v.MediaType, math.MaxInt64-1)
	if errors.Is(err, attachments.ErrBroken) {
		return 0, attachments.Discard(ctx, im.tx, id)
	}
	return id, err
}

// comments stores the comments on a page. marked has the comments whose text is
// in its newest version.
func (im *importer) comments(ctx context.Context, page int64, p *Page, marked map[string]bool) error {
	type written struct {
		id, root int64
		inline   bool
	}
	done := map[string]written{}
	markers := map[string]bool{}
	for _, c := range inOrder(p.Comments) {
		doc, err := im.document(c.Newest().Text)
		if err != nil {
			return err
		}
		data, err := inJSON(doc)
		if err != nil {
			return err
		}
		author, err := im.account(ctx, c.Author)
		if err != nil {
			return err
		}
		newest := c.Newest()
		modified := im.date(newest.Created, im.now)
		created := im.date(c.Created, modified)
		var parent, root *int64
		var marker, resolver *string
		inline, anchored, resolution, selection := c.Inline, true, "open", ""
		if at, reply := done[c.ParentID]; reply {
			parent, root, inline = &at.id, &at.root, at.inline
		} else if inline {
			ref := c.Marker
			if ref == "" || markers[ref] || len(ref) > 200 {
				ref = rand.Text()
			}
			markers[ref] = true
			marker, anchored, selection = &ref, marked[ref], c.Selection
			if c.Status == "resolved" || c.Status == "reopened" {
				resolution = c.Status
				if c.Resolver != "" {
					id, err := im.account(ctx, c.Resolver)
					if err != nil {
						return err
					}
					resolver = &id
				}
			}
			if !anchored && resolution != "resolved" {
				im.note("Comments on a text that isn't on the page any more. They are in the list below the page.", p.Title)
			}
		}
		at := written{inline: inline}
		err = im.tx.QueryRow(ctx, `INSERT INTO comments (page_id, parent_id, root_id, inline, author_id, created_at, modified_at, version, message, document, marker, selection, anchored, resolution, resolver_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::jsonb, $11, $12, $13, $14, $15) RETURNING id`,
			page, parent, root, inline, author, created, modified, min(max(1, newest.Number), 1<<30), cut(newest.Message, maxMessage), data, marker, selection, anchored, resolution, resolver).Scan(&at.id)
		if err != nil {
			return err
		}
		if at.root = at.id; root != nil {
			at.root = *root
		}
		done[c.ID] = at
		im.commentsWritten++
	}
	return nil
}

// inOrder has every comment before its replies, and otherwise the older one first.
func inOrder(all []*Comment) []*Comment {
	below := map[string][]*Comment{}
	for _, c := range all { // they are in the order of their ids
		below[c.ParentID] = append(below[c.ParentID], c)
	}
	out := below[""]
	for i := 0; i < len(out); i++ {
		out = append(out, below[out[i].ID]...)
	}
	return out
}

// connectReplies finds what each comment answers. Whatever answers nothing on
// its page, or in the end itself, stands by itself.
func (e *Export) connectReplies(p *Page) {
	at := map[string]*Comment{}
	for _, c := range p.Comments {
		at[c.ID] = c
	}
	for _, c := range p.Comments {
		if c.ParentID == "" {
			continue
		}
		ends := at[c.ParentID] != nil
		seen := map[string]bool{c.ID: true}
		for up := at[c.ParentID]; ends && up != nil; up = at[up.ParentID] {
			if ends = !seen[up.ID]; ends {
				seen[up.ID] = true
			}
		}
		if !ends {
			e.note("Replies to a comment that isn't in the export. They stand by themselves.", p.Title)
			c.ParentID = ""
		}
	}
}

// about fills in where on the page a comment is, from the properties that
// Confluence keeps with it.
func (e *Export) about(c *Comment, r *record) {
	of := e.raw.properties[r.id]
	for _, id := range r.properties {
		if p := e.raw.property[id]; p[0] != "" {
			if of == nil {
				of = map[string]string{}
			}
			of[p[0]] = cmp.Or(of[p[0]], p[1])
		}
	}
	c.Marker, c.Selection = of["inline-marker-ref"], of["inline-original-selection"]
	c.Inline = c.Marker != "" || c.Selection != "" && strings.EqualFold(of["inline-comment"], "true")
	c.Status = strings.ToLower(of["status"])
	c.Resolver = e.who(of["status-lastmodifier"])
}

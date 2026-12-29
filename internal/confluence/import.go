package confluence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

const (
	// The limits that the API has too.
	maxTitle, maxName, maxMessage, maxDescription = 255, 200, 1000, 5000
	// gap is the distance between neighbours in the tree, as in the package pages.
	gap = 1 << 20
	// Versions are sent to the database when they have this much text.
	batchSize = 4 << 20
	// importLock lets one import run at a time.
	importLock = 7_301_225
)

type ImportOptions struct {
	// Owner is the id of the account that gets the spaces.
	Owner string
	// Versions is how many versions of each page to bring, from the newest. 0 is all.
	Versions int
	// Progress hears how many pages are done, of all in the export. It can be nil.
	Progress func(done, all int)
}

var errImported = errors.New("it was imported before")

// Import copies the spaces with their pages, files and comments. A space arrives whole or not at
// all, and one that was imported before is left alone. So after a failure the
// same import can run again. It says on w what it did.
func (e *Export) Import(ctx context.Context, db *pgxpool.Pool, o ImportOptions, w io.Writer) error {
	var failed []error
	before := e.Notes
	e.Notes = nil
	defer func() { e.Notes = before }()
	all, passed := 0, 0
	for _, s := range e.Spaces {
		all += len(s.Pages)
	}
	tell := o.Progress
	for _, s := range e.Spaces {
		if tell != nil {
			start := passed
			o.Progress = func(done, _ int) { tell(start+done, all) }
			tell(start, all)
		}
		passed += len(s.Pages)
		var done *importer
		notes := e.Notes
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) (err error) {
			done, err = e.importSpace(ctx, tx, s, o, w)
			return err
		})
		if err == nil {
			_, err = fmt.Fprintf(w, "%q (%q): %d pages with %d versions, %d files and %d comments were imported.\n", s.Name, s.Key, len(s.Pages), done.written, done.filesWritten, done.commentsWritten)
			if err != nil {
				return err
			}
			continue
		}
		e.Notes = notes
		if ctx.Err() != nil {
			return fmt.Errorf("stopped at the space %q, of which nothing was imported: %w", s.Key, ctx.Err())
		}
		if errors.Is(err, errImported) {
			_, err = fmt.Fprintf(w, "%q (%q) was imported before. It was left alone.\n", s.Name, s.Key)
			if err != nil {
				return err
			}
			continue
		}
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.ConstraintName == "spaces_key" {
			err = errors.New("another space here has this key")
		}
		failed = append(failed, fmt.Errorf("nothing of the space %q was imported: %w", s.Key, err))
	}
	if tell != nil {
		tell(all, all)
	}
	var b strings.Builder
	e.writeNotes(&b)
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	return errors.Join(failed...)
}

// importer writes one space.
type importer struct {
	*Export
	tx                            pgx.Tx
	options                       ImportOptions
	now                           time.Time
	space                         int64
	people                        map[string]string // the accounts of people, by their key
	groups                        map[string]int64  // by their name in lower case
	titles                        map[string]bool   // those that pages here have already
	wanted                        map[string]bool   // those that pages have in the export
	ids                           map[string]int64  // of pages, by their id in the export
	last                          map[string]int64  // the last place below a page
	texts                         <-chan chan converted
	batch                         pgx.Batch
	size                          int
	written                       int
	filesWritten, commentsWritten int
}

// importSpace returns the importer, which has counted what it wrote.
func (e *Export) importSpace(ctx context.Context, tx pgx.Tx, s *Space, o ImportOptions, w io.Writer) (*importer, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", importLock); err != nil {
		return nil, err
	}
	var there bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM imported_spaces WHERE source_id = $1 AND source_key = $2)", s.ID, s.Key).Scan(&there); err != nil {
		return nil, err
	}
	if there {
		return nil, errImported
	}
	im := &importer{Export: e, tx: tx, options: o, now: time.Now(), people: map[string]string{}, groups: map[string]int64{}, titles: map[string]bool{}, wanted: map[string]bool{}, ids: map[string]int64{}, last: map[string]int64{}}
	author, err := im.account(ctx, s.Creator)
	if err != nil {
		return nil, err
	}
	kind, status := "global", "current"
	if s.Personal {
		kind = "personal"
	}
	if s.Archived {
		status = "archived"
	}
	about, err := im.description(s)
	if err != nil {
		return nil, err
	}
	name := cut(strings.TrimSpace(s.Name), maxName)
	if name == "" {
		name = s.Key
	}
	err = tx.QueryRow(ctx, `INSERT INTO spaces (key, name, description, type, status, author_id, owner_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, s.Key, name, about, kind, status, author, o.Owner, im.date(s.Created, im.now)).Scan(&im.space)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO imported_spaces (space_id, source_id, source_key) VALUES ($1, $2, $3)", im.space, s.ID, s.Key); err != nil {
		return nil, err
	}

	if err := im.permissions(ctx, s); err != nil {
		return nil, err
	}
	for _, p := range s.Pages {
		im.wanted[strings.TrimSpace(p.Title)] = true
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	im.texts = im.convert(ctx, s)
	for i, p := range s.Pages {
		if err := im.page(ctx, p); err != nil {
			return nil, fmt.Errorf("page %q: %w", p.Title, err)
		}
		if o.Progress != nil {
			o.Progress(i+1, len(s.Pages))
		}
		if n := i + 1; n%1000 == 0 {
			if _, err := fmt.Fprintf(w, "%q: %d of %d pages\n", s.Key, n, len(s.Pages)); err != nil {
				return nil, err
			}
		}
	}
	home, ok := im.ids[s.HomeID]
	if !ok {
		// Every space here starts with a page.
		if home, err = im.emptyHome(ctx, name); err != nil {
			return nil, err
		}
	}
	if err := im.flush(ctx); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, "UPDATE spaces SET homepage_id = $2 WHERE id = $1", im.space, home)
	return im, err
}

func (im *importer) page(ctx context.Context, p *Page) error {
	var parent *int64
	if id, ok := im.ids[p.ParentID]; ok && p.ParentID != "" {
		parent = &id
	}
	im.last[p.ParentID] += gap
	first := p.Versions[0]
	author, err := im.account(ctx, first.Author)
	if err != nil {
		return err
	}
	// The owner of a restricted page could see it, also without being in its list.
	// So its author doesn't become that.
	owner := author
	level, who := limits(p)
	if level != "none" {
		owner = im.options.Owner
	}
	title := im.title(p)
	versions := p.Versions
	numbers := make([]int, len(versions))
	for i, v := range versions {
		if i > 0 {
			numbers[i] = numbers[i-1]
		}
		numbers[i]++
		if v.Number > numbers[i] && v.Number < 1<<30 {
			numbers[i] = v.Number
		}
	}
	dates := make([]time.Time, len(versions))
	for i, v := range versions {
		other := im.now
		if i > 0 {
			other = dates[i-1]
		}
		dates[i] = im.date(v.Created, other)
	}
	end := len(versions) - 1
	var id int64
	err = im.tx.QueryRow(ctx, `INSERT INTO pages (space_id, parent_id, title, place, version, author_id, owner_id, created_at, modified_at, restriction)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		im.space, parent, title, im.last[p.ParentID], numbers[end], author, owner, dates[0], dates[end], level).Scan(&id)
	if err != nil {
		return err
	}
	im.ids[p.ID] = id
	im.batch.Queue("INSERT INTO imported_pages (page_id, space_id, source_id) VALUES ($1, $2, $3)", id, im.space, p.ID)
	if len(p.Labels) > 0 {
		im.batch.Queue("INSERT INTO page_labels (page_id, name) SELECT $1, unnest($2::text[])", id, p.Labels)
	}
	if err := im.restrict(ctx, id, p, who); err != nil {
		return err
	}
	if err := im.files(ctx, id, p); err != nil {
		return err
	}
	var marked map[string]bool
	for i := im.first(p); i <= end; i++ {
		v := versions[i]
		author, err := im.account(ctx, v.Author)
		if err != nil {
			return err
		}
		text, ok := <-im.texts
		if !ok {
			return ctx.Err()
		}
		doc := <-text
		if doc.err != nil {
			return doc.err
		}
		was := title
		if old := cut(strings.TrimSpace(v.Title), maxTitle); i < end && old != "" {
			was = old
		}
		im.batch.Queue(`INSERT INTO page_versions (page_id, number, title, document, author_id, created_at, message) VALUES ($1, $2, $3, $4::text::jsonb, $5, $6, $7)`,
			id, numbers[i], was, doc.json, author, dates[i], cut(v.Message, maxMessage))
		im.written++
		marked = doc.marked
		if im.size += len(doc.json); im.size > batchSize {
			if err := im.flush(ctx); err != nil {
				return err
			}
		}
	}
	return im.comments(ctx, id, p, marked)
}

// first is the index of the oldest version to bring.
func (im *importer) first(p *Page) int {
	if keep := im.options.Versions; keep > 0 {
		return max(0, len(p.Versions)-keep)
	}
	return 0
}

type converted struct {
	json string
	// marked has the comments whose text is in it.
	marked map[string]bool
	err    error
}

func inJSON(doc *storageformat.Node) (string, error) {
	data, err := json.Marshal(doc)
	return string(data), err
}

// convert turns the texts of a space into documents, in the order in which page
// takes them. That is most of the work, so it uses several processors. Only a
// few texts are in memory at a time.
func (im *importer) convert(ctx context.Context, s *Space) <-chan chan converted {
	queue := make(chan chan converted, min(8, runtime.GOMAXPROCS(0)))
	go func() {
		defer close(queue)
		for _, p := range s.Pages {
			for _, v := range p.Versions[im.first(p):] {
				done := make(chan converted, 1)
				select {
				case queue <- done:
				case <-ctx.Done():
					return
				}
				go func() {
					doc, err := im.document(v.Text)
					if err != nil {
						done <- converted{err: err}
						return
					}
					text, err := inJSON(doc)
					done <- converted{text, storageformat.Marked(doc), err}
				}()
			}
		}
	}()
	return queue
}

func (im *importer) flush(ctx context.Context) error {
	err := im.tx.SendBatch(ctx, &im.batch).Close()
	im.batch, im.size = pgx.Batch{}, 0
	return err
}

func (im *importer) emptyHome(ctx context.Context, name string) (id int64, err error) {
	title := im.free(name)
	err = im.tx.QueryRow(ctx, "INSERT INTO pages (space_id, title, place, author_id, owner_id) VALUES ($1, $2, 0, $3, $3) RETURNING id", im.space, title, im.options.Owner).Scan(&id)
	if err != nil {
		return 0, err
	}
	im.batch.Queue(`INSERT INTO page_versions (page_id, number, title, document, author_id) VALUES ($1, 1, $2, '{"type": "doc"}', $3)`, id, title, im.options.Owner)
	im.note("Spaces that got an empty home page.", name)
	return id, nil
}

// title finds one that no other page of the space has.
func (im *importer) title(p *Page) string {
	own := strings.TrimSpace(p.Title)
	title := own
	if title == "" {
		title = "Untitled"
	}
	if own != title || im.titles[title] || utf8.RuneCountInString(title) > maxTitle {
		title = im.free(title)
		im.note("Pages that got another title, because theirs was empty, too long or taken. Links to them by title don't lead there.", title)
	}
	im.titles[title] = true
	return title
}

// free changes a title until neither a page here nor one still to come has it.
func (im *importer) free(title string) string {
	for n := 1; ; n++ {
		end := ""
		if n > 1 {
			end = fmt.Sprintf(" (%d)", n)
		}
		try := cut(title, maxTitle-len(end)) + end
		if !im.titles[try] && !im.wanted[try] {
			im.titles[try] = true
			return try
		}
	}
}

// account returns whose id stands for a person of the export. People are matched
// with real accounts in a later step. Until then each is someone who can't sign in.
func (im *importer) account(ctx context.Context, key string) (id string, err error) {
	if id = im.people[key]; id != "" {
		return id, nil
	}
	p := im.People[key]
	if p == nil {
		p = &Person{Key: key, Name: key}
	}
	source := p.FullName
	if source == "" {
		source = p.Name
	}
	err = im.tx.QueryRow(ctx, "SELECT user_id::text FROM imported_people WHERE source_key = $1 AND name = $2", key, source).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Everyone can read names, so an address isn't one.
		shown, _, _ := strings.Cut(source, "@")
		if shown = cut(strings.TrimSpace(shown), maxName); shown == "" {
			shown = "Unknown person"
		}
		err = im.tx.QueryRow(ctx, "INSERT INTO users (name, active) VALUES ($1, false) RETURNING id::text", shown).Scan(&id)
		if err == nil {
			_, err = im.tx.Exec(ctx, "INSERT INTO imported_people (source_key, name, email, user_id) VALUES ($1, $2, $3, $4)", key, source, p.Email, id)
		}
	}
	if err != nil {
		return "", err
	}
	im.people[key] = id
	return id, nil
}

func (e *Export) document(t *Text) (*storageformat.Node, error) {
	if t == nil || t.Size == 0 {
		return &storageformat.Node{Type: "doc"}, nil
	}
	text, err := e.Read(t)
	if err != nil {
		return nil, err
	}
	switch {
	case t.Kind != StorageFormat:
		return storageformat.ToDoc(paragraphs(text)), nil
	case t.Size > maxPage:
		return storageformat.Whole(text), nil
	}
	return storageformat.ToDoc(text), nil
}

// paragraphs writes plain text in the storage format.
func paragraphs(text string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if part = strings.Trim(part, "\n"); part != "" {
			b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(part), "\n", "<br/>") + "</p>")
		}
	}
	return b.String()
}

// description is the words of a space's description, which has no formatting here.
func (e *Export) description(s *Space) (string, error) {
	doc, err := e.document(s.Description)
	if err != nil {
		return "", err
	}
	var parts []string
	var walk func(nodes []*storageformat.Node) string
	walk = func(nodes []*storageformat.Node) string {
		words := ""
		for _, n := range nodes {
			switch {
			case n.Type == "text":
				words += n.Text
			case n.Type == "hardBreak":
				words += "\n"
			default:
				if own := walk(n.Content); own != "" {
					parts = append(parts, own)
				}
			}
		}
		return words
	}
	walk(doc.Content)
	return cut(strings.TrimSpace(strings.Join(parts, "\n")), maxDescription), nil
}

// date replaces one that is missing, or older than any wiki.
func (im *importer) date(t, other time.Time) time.Time {
	if t.Year() < 1990 || t.Year() > 9999 {
		return other
	}
	return t
}

// cut keeps the first characters of a text.
func cut(text string, most int) string {
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:most]))
}

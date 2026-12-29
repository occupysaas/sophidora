// Package confluence reads the XML exports of Confluence. It is written from
// XWiki's guide to the format (Creative Commons Attribution),
// https://www.xwiki.org/xwiki/bin/view/documentation/extensions/admin/confluence/xml-format/,
// and not from any code. The design is in
// docs/superpowers/specs/2026-12-28-i1-read-export-design.md.
package confluence

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Export is an opened export. Its texts and files stay on the disk.
type Export struct {
	// Cloud says that it comes from Confluence Cloud, not from a server.
	Cloud bool
	// Site says that it is a backup of all spaces.
	Site   bool
	Made   string
	Spaces []*Space
	// People are by their key, those who only have an account by their name.
	People map[string]*Person
	// Others counts the objects that this package doesn't read, by class.
	Others map[string]int
	// Fixed counts characters that XML can't have.
	Fixed int
	Notes []*Note

	zip      *zip.ReadCloser
	files    map[string]*zip.File
	texts    *os.File
	textSize int64
	raw      *raw
	// only is the key of the exported space, and place the time zone of the dates.
	only  string
	place *time.Location
}

// Note is something that a person should know before importing.
type Note struct {
	Text  string
	Count int
	// Examples has the first few titles or names.
	Examples []string
}

func (e *Export) note(text, example string) {
	for _, n := range e.Notes {
		if n.Text == text {
			n.Count++
			if len(n.Examples) < 5 && example != "" {
				n.Examples = append(n.Examples, example)
			}
			return
		}
	}
	n := &Note{Text: text, Count: 1}
	if example != "" {
		n.Examples = []string{example}
	}
	e.Notes = append(e.Notes, n)
}

type Space struct {
	ID, Key, Name string
	Archived      bool
	Personal      bool
	HomeID        string
	Description   *Text
	Created       time.Time
	Creator       string
	// Pages has a page before the pages below it, and siblings in order.
	Pages       []*Page
	Permissions []Permission
	// Posts counts blog posts, which aren't read.
	Posts int
}

type Page struct {
	ID, ParentID string
	Title        string
	// Versions are from old to new. The last one is the page as it is now.
	Versions     []Version
	Files        []*File
	Comments     []*Comment
	Restrictions []Permission
	// Labels are in order, each once.
	Labels []string
}

func (p *Page) Newest() Version { return p.Versions[len(p.Versions)-1] }

type Version struct {
	ID      string
	Number  int
	Title   string
	Author  string // a key of People, or a name that isn't there
	Created time.Time
	Message string
	Text    *Text // nil if the export has none
}

type Comment struct {
	ID, ParentID string
	Author       string // who began it
	Created      time.Time
	Versions     []Version
	// Inline says that it is about a text on the page. The text has Marker as its
	// ref there, and Selection is what it was. A reply doesn't always have these.
	Inline            bool
	Marker, Selection string
	// Status is open, resolved, reopened, dangling or empty.
	Status, Resolver string
}

func (c *Comment) Newest() Version { return c.Versions[len(c.Versions)-1] }

type File struct {
	ID       string
	Versions []FileVersion
}

type FileVersion struct {
	Version
	MediaType string
	Size      int64
	// Path is where the file is in the export. Empty if it isn't there.
	Path string
}

// Permission lets someone do Type. Everyone means also people without an account.
type Permission struct {
	Type, Person, Group string
	Everyone            bool // also without an account
	Members             bool // everyone with an account
	Administrators      bool // those of the site
}

type Person struct{ Key, Name, FullName, Email string }

// app says whether it is an account that Confluence Cloud made for an app.
func (p *Person) app() bool {
	return strings.HasSuffix(strings.ToLower(p.Name), "@connect.atlassian.com")
}

// The kinds of Text.
const (
	WikiMarkup    = 0
	PlainText     = 1
	StorageFormat = 2
)

// Text is the body of a page or comment, in the temporary file.
type Text struct {
	Kind int
	Size int64
	at   int64
}

// Read gets a text.
func (e *Export) Read(t *Text) (string, error) {
	data := make([]byte, t.Size)
	if _, err := e.texts.ReadAt(data, t.at); err != nil {
		return "", fmt.Errorf("read a text from the temporary file: %w", err)
	}
	return string(data), nil
}

// OpenFile reads an attached file.
func (e *Export) OpenFile(path string) (io.ReadCloser, error) {
	f := e.files[path]
	if f == nil {
		return nil, os.ErrNotExist
	}
	return f.Open()
}

func (e *Export) Close() error {
	return errors.Join(e.zip.Close(), e.texts.Close())
}

// Open reads the structure of an export. It keeps the texts in a temporary file,
// which needs as much space as they have.
func Open(path string) (_ *Export, err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("the export has to be the zip file that Confluence made: %w", err)
	}
	e := &Export{zip: z, files: map[string]*zip.File{}, People: map[string]*Person{}, Others: map[string]int{}, place: time.UTC, raw: newRaw()}
	defer func() {
		if err != nil {
			_ = z.Close()
			if e.texts != nil {
				_ = e.texts.Close()
			}
		}
	}()
	if e.texts, err = os.CreateTemp("", "sophidora-export-"); err != nil {
		return nil, err
	}
	// Without a name, nothing is left behind even if the program is stopped.
	// Windows can't do that.
	if err := os.Remove(e.texts.Name()); err != nil {
		return nil, err
	}
	for _, f := range z.File {
		// Some exports have a space before the name.
		e.files[strings.TrimSpace(f.Name)] = f
	}
	if err := e.readDescriptor(); err != nil {
		return nil, err
	}
	if e.files["entities.xml"] == nil {
		return nil, errors.New("the zip file has no entities.xml, so it isn't an XML export of Confluence")
	}
	entities, err := e.files["entities.xml"].Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = entities.Close() }()
	clean := newCleaner(entities)
	texts := bufio.NewWriterSize(e.texts, 1<<20)
	if err := readObjects(clean, func(o *object) error { return e.keep(o, texts) }); err != nil {
		return nil, err
	}
	if err := texts.Flush(); err != nil {
		return nil, fmt.Errorf("write the texts to the temporary file: %w", err)
	}
	e.Fixed = clean.Fixed
	e.connect()
	e.raw = nil
	return e, nil
}

// readDescriptor reads exportDescriptor.properties. An export can do without it.
func (e *Export) readDescriptor() error {
	f := e.files["exportDescriptor.properties"]
	if f == nil {
		e.note("The export doesn't say where it comes from. Dates are read as UTC.", "")
		return nil
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return err
	}
	values := map[string]string{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if made, comment := strings.CutPrefix(line, "#"); comment {
			if e.Made == "" {
				e.Made = made
			}
			continue
		}
		if name, value, ok := strings.Cut(line, "="); ok {
			values[strings.TrimSpace(name)] = strings.ReplaceAll(strings.TrimSpace(value), `\`, "")
		}
	}
	e.Cloud = values["source"] == "cloud"
	e.Site = values["exportType"] == "all"
	if !e.Site {
		e.only = values["spaceKey"]
	}
	// Confluence Cloud names the zone of whoever exported, but writes its times in UTC.
	if zone := values["timezoneId"]; zone != "" && !e.Cloud {
		if place, err := time.LoadLocation(zone); err == nil {
			e.place = place
		} else {
			e.note("The time zone of the export isn't known. Dates are read as UTC.", zone)
		}
	}
	return nil
}

func (e *Export) time(text string) time.Time {
	t, _ := time.ParseInLocation(time.DateTime, strings.TrimSpace(text), e.place)
	return t
}

func number(text string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(text))
	return n
}

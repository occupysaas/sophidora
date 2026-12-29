package confluence

import (
	"cmp"
	"fmt"
	"io"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/sophidora/internal/labels"
)

// record is a page, comment or file, or one of their old versions.
type record struct {
	id, title, space, parent, container, original string
	status, author, message, mediaType            string
	position                                      string
	number                                        int
	size                                          int64
	created, begun                                time.Time
	creator                                       string
	children, old, comments, files, texts         []string
	properties, labels                            []string
}

type restriction struct {
	Permission
	set string
}

// labelled says that some content has a label.
type labelled struct{ label, content string }

// raw has what the file says, until connect puts it together.
type raw struct {
	spaces                        map[string]*Space
	descriptions                  map[string]string // of a space, by its id
	pages, posts, comments, files map[string]*record
	texts, textOf                 map[string]*Text // by their id, and by whose they are
	about                         map[string]*record
	restrictions                  []restriction
	sets                          map[string]string // the page of a set of restrictions
	permissions                   map[string][]Permission
	keyOf                         map[string]string            // of a person, by name
	property                      map[string][2]string         // name and value, by its id
	properties                    map[string]map[string]string // the same by whose they are
	labels                        map[string][2]string         // namespace and name
	labelled                      map[string]labelled
}

func newRaw() *raw {
	return &raw{spaces: map[string]*Space{}, descriptions: map[string]string{}, pages: map[string]*record{}, posts: map[string]*record{}, comments: map[string]*record{},
		files: map[string]*record{}, texts: map[string]*Text{}, textOf: map[string]*Text{}, about: map[string]*record{}, sets: map[string]string{},
		permissions: map[string][]Permission{}, keyOf: map[string]string{},
		property: map[string][2]string{}, properties: map[string]map[string]string{},
		labels: map[string][2]string{}, labelled: map[string]labelled{}}
}

// commentProperties are named in the public documentation of Confluence's Java API.
var commentProperties = map[string]bool{"inline-comment": true, "inline-marker-ref": true, "inline-original-selection": true, "status": true, "status-lastmodifier": true}

// inText undoes what Confluence does to the end of CDATA in a text, which is in
// CDATA itself: it writes "]] >". Code can have these characters too, so only
// those are changed that stand where CDATA ends.
var inText = strings.NewReplacer("]] ></ac:plain-text-", "]]></ac:plain-text-", "]] ><![CDATA[", "]]><![CDATA[")

// keep takes from an object what is needed. Texts go to the temporary file.
func (e *Export) keep(o *object, texts io.Writer) error {
	v := o.values
	first := func(names ...string) string {
		for _, name := range names {
			if text := strings.TrimSpace(v[name]); text != "" {
				return text
			}
		}
		return ""
	}
	switch o.class {
	case "Space":
		e.raw.spaces[o.id] = &Space{ID: o.id, Key: first("key"), Name: cmp.Or(first("name"), first("key")), HomeID: first("homePage"),
			Archived: strings.EqualFold(first("spaceStatus"), "archived"), Personal: strings.EqualFold(first("spaceType"), "personal"),
			Created: e.time(v["creationDate"]), Creator: first("creator", "creatorName")}
		if id := first("description"); id != "" {
			e.raw.descriptions[o.id] = id
		}
	case "Page", "BlogPost", "Comment", "Attachment", "SpaceDescription":
		size, _ := strconv.ParseInt(first("fileSize"), 10, 64)
		r := &record{id: o.id, title: first("title", "fileName"), space: first("space"), parent: first("parent"), container: first("containerContent", "content"),
			original: first("originalVersion", "originalVersionId"), status: strings.ToLower(first("contentStatus")), author: first("lastModifier", "lastModifierName", "creator", "creatorName"),
			message: first("versionComment", "comment"), mediaType: first("contentType"), position: first("position"), number: number(first("version", "attachmentVersion")), size: size,
			created: e.time(first("lastModificationDate", "creationDate")), children: append(o.lists["children"], o.lists["childrens"]...), old: o.lists["historicalVersions"],
			comments: o.lists["comments"], files: o.lists["attachments"], texts: o.lists["bodyContents"],
			begun: e.time(first("creationDate")), creator: first("creator", "creatorName"), properties: o.lists["contentProperties"], labels: o.lists["labellings"]}
		into := map[string]map[string]*record{"Page": e.raw.pages, "BlogPost": e.raw.posts, "Comment": e.raw.comments, "Attachment": e.raw.files, "SpaceDescription": e.raw.about}[o.class]
		into[o.id] = r
	case "BodyContent":
		body := inText.Replace(v["body"])
		// Without a type, it is the old markup.
		text := &Text{Kind: number(v["bodyType"]), Size: int64(len(body)), at: e.textSize}
		if _, err := io.WriteString(texts, body); err != nil {
			return fmt.Errorf("write the texts to the temporary file: %w", err)
		}
		e.textSize += text.Size
		e.raw.texts[o.id] = text
		if owner := first("content"); owner != "" {
			e.raw.textOf[owner] = text
		}
	case "ContentProperty":
		// Other programs keep all kinds of things in these. Only what says where a comment is matters.
		name := first("name")
		if !commentProperties[name] {
			e.Others[o.class]++
			break
		}
		e.raw.property[o.id] = [2]string{name, v["stringValue"]}
		if owner := first("contentEntity", "content"); owner != "" {
			if e.raw.properties[owner] == nil {
				e.raw.properties[owner] = map[string]string{}
			}
			e.raw.properties[owner][name] = v["stringValue"]
		}
	case "ConfluenceUserImpl":
		p := e.person(o.id)
		p.Name, p.Email = cmp.Or(first("name"), p.Name), cmp.Or(first("email"), p.Email)
		// Confluence Cloud has no other place for the address.
		if a, err := mail.ParseAddress(p.Name); p.Email == "" && err == nil && a.Address == p.Name && !p.app() {
			p.Email = p.Name
		}
		if p.Name != "" {
			e.raw.keyOf[strings.ToLower(p.Name)] = o.id
		}
	case "InternalUser":
		// Only backups of a site have these. They have no key, so connect joins them by name.
		if name := first("name"); name != "" {
			p := e.person("name:" + strings.ToLower(name))
			p.Name, p.FullName, p.Email = name, first("displayName"), first("emailAddress")
		}
	case "SpacePermission":
		if strings.EqualFold(first("active"), "false") {
			break
		}
		id, all := first("space", "spaceId"), first("allUsersSubject")
		e.raw.permissions[id] = append(e.raw.permissions[id], Permission{Type: first("type"), Person: first("userSubject", "userName"), Group: first("group"),
			Everyone: all == "anonymous-users", Members: all == "all-licensed-users", Administrators: all == "all-product-admins"})
	case "ContentPermission":
		e.raw.restrictions = append(e.raw.restrictions, restriction{Permission{Type: first("type"), Person: first("userSubject", "userName"), Group: first("groupName")}, first("owningSet")})
	case "Label":
		e.raw.labels[o.id] = [2]string{strings.ToLower(first("namespace")), first("name")}
	case "Labelling":
		e.raw.labelled[o.id] = labelled{first("label"), first("content", "lableable", "labelable")}
	case "ContentPermissionSet":
		e.raw.sets[o.id] = first("owningContent")
	default:
		e.Others[o.class]++
	}
	return nil
}

func (e *Export) person(key string) *Person {
	if e.People[key] == nil {
		e.People[key] = &Person{Key: key}
	}
	return e.People[key]
}

// who turns a key or a name into a key of People. An unknown one stays as it is.
func (e *Export) who(text string) string {
	if e.People[text] != nil {
		return text
	}
	if key := e.raw.keyOf[strings.ToLower(text)]; key != "" {
		return key
	}
	if key := "name:" + strings.ToLower(text); e.People[key] != nil {
		return key
	}
	return text
}

// newest finds what a record is a version of. Links between the two can be
// missing on one side, so connect filled in the other before.
func newest(all map[string]*record, id string) *record {
	r := all[id]
	for range 10 {
		if r == nil || r.original == "" {
			return r
		}
		r = all[r.original]
	}
	return nil
}

// link says for each old version what it belongs to, also if only the newest one says so.
func link(all map[string]*record) {
	for _, r := range all {
		for _, id := range r.old {
			if old := all[id]; old != nil && old.original == "" && id != r.id {
				old.original = r.id
			}
		}
	}
}

// versions returns each newest record with its versions, from old to new, and
// those that belong to nothing. Drafts of a page aren't versions of it.
func versions(all map[string]*record) (map[string][]*record, []*record) {
	found := map[string][]*record{}
	var lost []*record
	for _, id := range slices.SortedFunc(keys(all), byID) {
		r := all[id]
		if n := newest(all, id); n != nil && (n == r || !gone(r)) {
			found[n.id] = append(found[n.id], r)
		} else {
			lost = append(lost, r)
		}
	}
	for id, list := range found {
		slices.SortFunc(list, func(a, b *record) int {
			// The one without an original is the newest, whatever its number.
			if (a.id == id) != (b.id == id) {
				if a.id == id {
					return 1
				}
				return -1
			}
			return cmp.Or(cmp.Compare(a.number, b.number), a.created.Compare(b.created), byID(a.id, b.id))
		})
	}
	return found, lost
}

func byID(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) }

func (e *Export) version(r *record) Version {
	text := e.raw.textOf[r.id]
	for _, id := range r.texts {
		if text == nil {
			text = e.raw.texts[id]
		}
	}
	return Version{ID: r.id, Number: r.number, Title: r.title, Author: e.who(r.author), Created: r.created, Message: r.message, Text: text}
}

// numbered checks that the numbers go up. Some exports have one twice.
func (e *Export) numbered(list []Version, title string) {
	for i := 1; i < len(list); i++ {
		if list[i].Number <= list[i-1].Number {
			e.note("Pages with a version number that is there twice. The versions are put in order by date.", title)
			list[i].Number = list[i-1].Number + 1
			for j := i + 1; j < len(list); j++ {
				list[j].Number = max(list[j].Number, list[j-1].Number+1)
			}
			return
		}
	}
}

// connect puts spaces, pages, versions and the rest together. Nothing in the
// file can be relied on to be there, so whatever has no place is noted.
func (e *Export) connect() {
	raw := e.raw
	for _, p := range e.People {
		// The same person, once with a key and once as an account.
		name, account := strings.CutPrefix(p.Key, "name:")
		if key := raw.keyOf[name]; account && key != "" {
			same := e.People[key]
			same.FullName, same.Email = p.FullName, cmp.Or(same.Email, p.Email)
			delete(e.People, p.Key)
		}
	}
	for _, all := range []map[string]*record{raw.pages, raw.comments, raw.files} {
		link(all)
	}

	spaces := map[string]*Space{}
	for id, s := range raw.spaces {
		if e.only != "" && !strings.EqualFold(s.Key, e.only) && slices.ContainsFunc(values(raw.spaces), func(o *Space) bool { return strings.EqualFold(o.Key, e.only) }) {
			e.note("Other spaces are in the file, although one was exported. Confluence does that sometimes. They are left out.", s.Key)
			continue
		}
		spaces[id] = s
		if about := raw.about[raw.descriptions[id]]; about != nil {
			s.Description = e.version(about).Text
		}
		for _, p := range raw.permissions[id] {
			p.Person = e.who(p.Person)
			s.Permissions = append(s.Permissions, p)
		}
		s.Creator = e.who(s.Creator)
		e.Spaces = append(e.Spaces, s)
	}
	slices.SortFunc(e.Spaces, func(a, b *Space) int { return cmp.Or(cmp.Compare(a.Key, b.Key), byID(a.ID, b.ID)) })
	for _, r := range raw.posts {
		if s := spaces[r.space]; s != nil && r.original == "" && !gone(r) {
			s.Posts++
		}
	}
	pages := e.connectPages(spaces)
	e.connectComments(pages)
	e.connectFiles(pages)
	e.connectLabels(pages)
	for _, r := range raw.restrictions {
		if at := newest(raw.pages, raw.sets[r.set]); at != nil && pages[at.id] != nil {
			r.Person = e.who(r.Person)
			pages[at.id].Restrictions = append(pages[at.id].Restrictions, r.Permission)
		}
	}
	e.sortNotes()
}

func (e *Export) sortNotes() {
	slices.SortStableFunc(e.Notes, func(a, b *Note) int { return cmp.Compare(a.Text, b.Text) })
}

func values[K comparable, V any](m map[K]V) []V {
	all := make([]V, 0, len(m))
	for _, v := range m {
		all = append(all, v)
	}
	return all
}

var leftOut = map[string]string{"draft": "Drafts. They are left out.", "deleted": "Pages in the trash. They are left out."}

func gone(r *record) bool { return leftOut[r.status] != "" }

func (e *Export) connectPages(spaces map[string]*Space) map[string]*Page {
	raw := e.raw
	// Some pages don't name their parent, but the parent names them.
	for _, r := range raw.pages {
		if n := newest(raw.pages, r.id); n == r {
			for _, id := range r.children {
				if child := raw.pages[id]; child != nil && child.parent == "" && id != r.id {
					child.parent = r.id
				}
			}
		}
	}
	found, lost := versions(raw.pages)
	for _, r := range lost {
		if gone(r) {
			e.note(leftOut[r.status], r.title)
		} else {
			e.note("Old versions of pages that aren't in the export. They are left out.", r.title)
		}
	}
	pages := map[string]*Page{}
	titles := map[string]bool{}
	for _, id := range slices.SortedFunc(keys(found), byID) {
		r, list := raw.pages[id], found[id]
		s := spaces[r.space]
		switch {
		case gone(r):
			e.note(leftOut[r.status], r.title)
			continue
		case s == nil:
			if raw.spaces[r.space] == nil {
				e.note("Pages of a space that isn't in the export. They are left out.", r.title)
			}
			continue
		case r.status != "" && r.status != "current":
			e.note("Pages with a status that we don't know. They are read as normal pages.", r.title+": "+r.status)
		}
		p := &Page{ID: id, Title: r.title}
		if r.title == "" {
			e.note("Pages without a title.", id)
		} else if key := r.space + "\n" + r.title; titles[key] {
			e.note("Pages with the same title as another page of their space.", r.title)
		} else {
			titles[key] = true
		}
		for _, old := range list {
			p.Versions = append(p.Versions, e.version(old))
		}
		e.numbered(p.Versions, r.title)
		pages[id] = p
	}
	below, top := map[string][]*Page{}, map[string][]*Page{}
	for _, id := range slices.SortedFunc(keys(pages), byID) {
		p, r := pages[id], raw.pages[id]
		if parent := newest(raw.pages, r.parent); r.parent != "" {
			if parent == nil || pages[parent.id] == nil || parent.space != r.space {
				e.note("Pages whose parent isn't in the export. They go to the top of the space.", p.Title)
			} else {
				p.ParentID = parent.id
			}
		}
	}
	// A page can't be below itself.
	checked := map[string]bool{}
	for _, id := range slices.SortedFunc(keys(pages), byID) {
		way := map[string]bool{}
		for at := pages[id]; !checked[at.ID]; at = pages[at.ParentID] {
			way[at.ID], checked[at.ID] = true, true
			if way[at.ParentID] {
				e.note("Pages that are below themselves. They go to the top of the space.", at.Title)
				at.ParentID = ""
			}
			if at.ParentID == "" {
				break
			}
		}
	}
	for id, p := range pages {
		if p.ParentID == "" {
			top[raw.pages[id].space] = append(top[raw.pages[id].space], p)
		} else {
			below[p.ParentID] = append(below[p.ParentID], p)
		}
	}
	for _, s := range e.Spaces {
		// Its home page can be named by an old version.
		if home := newest(raw.pages, s.HomeID); home != nil && pages[home.id] != nil {
			s.HomeID = home.id
		} else {
			s.HomeID = ""
			e.note("Spaces without a home page.", s.Key)
		}
		waiting := e.ordered(top[s.ID])
		for len(waiting) > 0 {
			p := waiting[0]
			s.Pages = append(s.Pages, p)
			waiting = append(e.ordered(below[p.ID]), waiting[1:]...)
		}
	}
	return pages
}

func keys[K comparable, V any](m map[K]V) func(func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// ordered sorts siblings: those with a position by that, then the others by title.
func (e *Export) ordered(list []*Page) []*Page {
	position := func(p *Page) int {
		if n, err := strconv.Atoi(e.raw.pages[p.ID].position); err == nil {
			return n
		}
		return int(^uint(0) >> 1)
	}
	slices.SortFunc(list, func(a, b *Page) int {
		return cmp.Or(cmp.Compare(position(a), position(b)), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), byID(a.ID, b.ID))
	})
	return list
}

// owners fills in what comments or files belong to where only the page says so.
func (e *Export) owners(all map[string]*record, list func(*record) []string) {
	for _, page := range e.raw.pages {
		for _, id := range list(page) {
			if r := all[id]; r != nil && r.container == "" {
				r.container = page.id
			}
		}
	}
}

// left says why something has no page here. A page that was left out was noted before.
func (e *Export) left(kind string, r *record) {
	if e.raw.pages[r.container] == nil && e.raw.posts[r.container] == nil && e.raw.about[r.container] == nil {
		e.note(kind+" of something that isn't in the export. They are left out.", r.title)
	}
}

func (e *Export) connectComments(pages map[string]*Page) {
	raw := e.raw
	e.owners(raw.comments, func(r *record) []string { return r.comments })
	found, _ := versions(raw.comments)
	for _, id := range slices.SortedFunc(keys(found), byID) {
		r := raw.comments[id]
		if gone(r) {
			continue
		}
		at := newest(raw.pages, r.container)
		if at == nil || pages[at.id] == nil {
			e.left("Comments", r)
			continue
		}
		c := &Comment{ID: id, ParentID: r.parent, Created: r.begun}
		if parent := newest(raw.comments, r.parent); parent != nil {
			c.ParentID = parent.id
		}
		e.about(c, r)
		for _, old := range found[id] {
			c.Versions = append(c.Versions, e.version(old))
		}
		c.Author = cmp.Or(e.who(r.creator), c.Versions[0].Author)
		if c.Created.IsZero() {
			c.Created = c.Versions[0].Created
		}
		pages[at.id].Comments = append(pages[at.id].Comments, c)
	}
	for _, id := range slices.SortedFunc(keys(pages), byID) {
		e.connectReplies(pages[id])
	}
}

func (e *Export) connectLabels(pages map[string]*Page) {
	raw := e.raw
	for _, page := range raw.pages {
		for _, id := range page.labels {
			if l, ok := raw.labelled[id]; ok && l.content == "" {
				raw.labelled[id] = labelled{l.label, page.id}
			}
		}
	}
	for _, id := range slices.SortedFunc(keys(raw.labelled), byID) {
		l := raw.labelled[id]
		label, ok := raw.labels[l.label]
		p := pages[l.content]
		switch {
		case p == nil:
			// Pages that were left out are noted already, and old versions don't matter.
			if raw.pages[l.content] == nil {
				e.note("Labels of something other than a page. They are left out.", label[1])
			}
		case !ok:
			e.note("Labels that are named, but aren't in the export.", p.Title)
		case label[0] != "" && label[0] != "global" && label[0] != "team":
			e.note("Labels that only one person or Confluence itself uses. They are left out.", p.Title)
		default:
			name, ok := labels.Fit(label[1])
			if !ok {
				e.note("Labels that are empty or too long. They are left out.", p.Title)
			} else if !slices.Contains(p.Labels, name) {
				p.Labels = append(p.Labels, name)
			}
		}
	}
	for _, p := range pages {
		slices.Sort(p.Labels)
	}
}

func (e *Export) connectFiles(pages map[string]*Page) {
	raw := e.raw
	e.owners(raw.files, func(r *record) []string { return r.files })
	found, _ := versions(raw.files)
	for _, id := range slices.SortedFunc(keys(found), byID) {
		r := raw.files[id]
		if gone(r) {
			continue
		}
		at := newest(raw.pages, r.container)
		if at == nil || pages[at.id] == nil {
			e.left("Files", r)
			continue
		}
		f := &File{ID: id}
		seen := map[string]bool{}
		for _, old := range found[id] {
			v := FileVersion{Version: e.version(old), MediaType: old.mediaType, Size: old.size}
			// The same version can be there twice.
			if key := fmt.Sprint(old.number, old.created); seen[key] {
				continue
			} else {
				seen[key] = true
			}
			path := fmt.Sprintf("attachments/%s/%s/%d", at.id, id, old.number)
			if e.files[path] != nil {
				v.Path = path
			} else {
				e.note("Versions of files that are listed, but aren't in the export.", old.title)
			}
			f.Versions = append(f.Versions, v)
		}
		pages[at.id].Files = append(pages[at.id].Files, f)
	}
}

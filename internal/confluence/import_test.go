package confluence

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

// owned returns a database with the account that gets the spaces.
func owned(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	db := storetest.New(t)
	owner, err := auth.AddUser(t.Context(), db, auth.User{Email: "ada@example.com", Name: "Ada"}, "")
	if err != nil {
		t.Fatal(err)
	}
	return db, owner
}

func importAll(t *testing.T, e *Export, db *pgxpool.Pool, o ImportOptions) string {
	t.Helper()
	var out strings.Builder
	if err := e.Import(t.Context(), db, o, &out); err != nil {
		t.Fatalf("Import = %v, after\n%s", err, out.String())
	}
	return out.String()
}

// rows runs a query whose rows are one text each.
func rows(t *testing.T, db *pgxpool.Pool, sql string) string {
	t.Helper()
	var all string
	if err := db.QueryRow(t.Context(), "SELECT coalesce(string_agg(line, E'\\n'), '') FROM ("+sql+") AS x(line)").Scan(&all); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return all
}

func user(key, name string) string {
	return fmt.Sprintf(`<object class="ConfluenceUserImpl" package="x"><id name="key">%s</id>%s%s</object>`, key, value("name", name), value("email", name+"@example.com"))
}

func old(id, of, number, title string, inside ...string) string {
	return entry("Page", id, append([]string{ref("space", "1"), value("title", title), ref("originalVersion", of), plain("version", number)}, inside...)...)
}

const versionsSQL = `SELECT concat_ws(' ', v.number, v.title, u.name, to_char(v.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), v.message, v.document #>> '{content,0,content,0,text}')
	FROM page_versions v JOIN users u ON u.id = v.author_id JOIN pages p ON p.id = v.page_id WHERE p.title = 'Brakes' ORDER BY v.number`

func brakes() []string {
	return []string{
		user("u1", "mei"), user("u2", "kim"),
		page("10", "Home"), page("12", "Wheels", ref("parent", "10"), plain("position", "2")),
		page("11", "Brakes", ref("parent", "10"), plain("position", "1"), plain("version", "7"), ref("lastModifier", "u2"), value("versionComment", "Shorter")),
		old("21", "11", "2", "Stopping", ref("lastModifier", "u1"), plain("lastModificationDate", "2025-07-02 03:04:05.678")),
		old("22", "11", "5", "Brakes", ref("lastModifier", "u9"), plain("lastModificationDate", "")),
		body("51", "11", "<p>Now</p>"), body("52", "21", "<p>First</p>"), body("53", "22", "<p>Then</p>"),
	}
}

func TestImport(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	e := read(t, brakes()...)
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "says", out, "\"Bicycles\" (\"BIKE\"): 3 pages with 5 versions, 0 files and 0 comments were imported.\n")
	equal(t, "tree", rows(t, db, "SELECT coalesce(o.title, '') || '>' || p.title FROM pages p LEFT JOIN pages o ON o.id = p.parent_id ORDER BY p.parent_id NULLS FIRST, p.place"), ">Home\nHome>Brakes\nHome>Wheels")
	equal(t, "space", rows(t, db, "SELECT concat_ws(' ', s.key, s.name, s.type, s.status, u.name, p.title) FROM spaces s JOIN users u ON u.id = s.owner_id JOIN pages p ON p.id = s.homepage_id"), "BIKE Bicycles global current Ada Home")
	// Berlin is two hours ahead in July. Numbers stay as they were, and a missing date is the one before.
	equal(t, "versions", rows(t, db, versionsSQL), "2 Stopping mei 2025-07-02 01:04  First\n5 Brakes u9 2025-07-02 01:04  Then\n7 Brakes kim 2026-01-02 02:04 Shorter Now")
	equal(t, "page", rows(t, db, "SELECT concat_ws(' ', p.version, a.name, o.name, p.created_at < p.modified_at, p.restriction) FROM pages p JOIN users a ON a.id = p.author_id JOIN users o ON o.id = p.owner_id WHERE title = 'Brakes'"), "7 mei mei t none")
	equal(t, "people can't sign in", rows(t, db, "SELECT concat_ws(' ', name, active, coalesce(email, 'none')) FROM users WHERE name <> 'Ada' AND name <> 'Unknown person' ORDER BY name"), "kim f none\nmei f none\nu9 f none")
	equal(t, "nobody else sees it", rows(t, db, "SELECT count(*)::text FROM space_permissions"), "0")

	// Once more.
	again := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "says", again, "\"Bicycles\" (\"BIKE\") was imported before. It was left alone.\n")
	equal(t, "no duplicates", rows(t, db, "SELECT (SELECT count(*) FROM spaces) || ' ' || (SELECT count(*) FROM pages) || ' ' || (SELECT count(*) FROM page_versions)"), "1 3 5")
}

func TestImportFewerVersions(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	importAll(t, read(t, brakes()...), db, ImportOptions{Owner: owner, Versions: 1})
	equal(t, "versions", rows(t, db, versionsSQL), "7 Brakes kim 2026-01-02 02:04 Shorter Now")
	equal(t, "still by who began it", rows(t, db, "SELECT u.name || ' ' || to_char(p.created_at, 'YYYY') FROM pages p JOIN users u ON u.id = p.author_id WHERE title = 'Brakes'"), "mei 2025")
}

// A space arrives whole or not at all, and the others still arrive.
func TestImportAfterAFailure(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	second := strings.NewReplacer(`>1<`, `>2<`, "Bicycles", "Cars", "BIKE", "CARS", `>10<`, `>30<`).Replace(space)
	third := strings.NewReplacer(`>1<`, `>3<`, "Bicycles", "Trains", "BIKE", "TRAIN", `>10<`, `>40<`).Replace(space)
	objects := append(brakes(), space, second, third, page("30", "Garage", ref("space", "2")), page("40", "Station", ref("space", "3")))
	objects[len(objects)-2] = strings.Replace(objects[len(objects)-2], ref("space", "1"), "", 1)
	objects[len(objects)-1] = strings.Replace(objects[len(objects)-1], ref("space", "1"), "", 1)
	e := open(t, map[string]string{"exportDescriptor.properties": "source=cloud\nexportType=all\n", "entities.xml": entities(objects...)})
	if _, err := db.Exec(t.Context(), `CREATE FUNCTION broken() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'the disk is full'; END $$;
		CREATE TRIGGER broken BEFORE INSERT ON page_versions FOR EACH ROW WHEN (NEW.title = 'Wheels') EXECUTE FUNCTION broken();
		INSERT INTO spaces (key, name, author_id, owner_id) SELECT 'cars', 'Ours', id, id FROM users`); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err := e.Import(t.Context(), db, ImportOptions{Owner: owner}, &out)
	if err == nil || !strings.Contains(err.Error(), "the disk is full") || !strings.Contains(err.Error(), "another space here has this key") {
		t.Errorf("Import = %v", err)
	}
	equal(t, "spaces", rows(t, db, "SELECT name FROM spaces ORDER BY name"), "Ours\nTrains")
	equal(t, "pages", rows(t, db, "SELECT title FROM pages"), "Station")
	if _, err := db.Exec(t.Context(), "DROP TRIGGER broken ON page_versions; UPDATE spaces SET key = 'OTHER' WHERE key = 'cars'"); err != nil {
		t.Fatal(err)
	}
	importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "spaces", rows(t, db, "SELECT name FROM spaces ORDER BY name"), "Bicycles\nCars\nOurs\nTrains")
	equal(t, "pages", rows(t, db, "SELECT title FROM pages ORDER BY title"), "Brakes\nGarage\nHome\nStation\nWheels")
	equal(t, "people are there once", rows(t, db, "SELECT name FROM users WHERE name IN ('mei', 'kim') ORDER BY name"), "kim\nmei")

	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if err := e.Import(stopped, db, ImportOptions{Owner: owner}, &out); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("Import after it was stopped = %v", err)
	}
}

func TestImportStrangePages(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	long := strings.Repeat("ü", 300)
	big := "<p>" + strings.Repeat("x", maxPage) + "</p>"
	e := read(t, page("11", "Same"), page("12", "Same"), page("13", "Same (2)"), page("14", ""), page("15", long), page("16", "Bicycles"),
		page("17", "Markup"), entry("BodyContent", "57", value("body", "h1. <Old>\nline\n\nnext"), ref("content", "17"), plain("bodyType", "0")),
		page("18", "Broken"), body("58", "18", "<p><b>"), page("19", "Big"), body("59", "19", big),
		page("20", "Seen"), entry("ContentPermissionSet", "80", ref("owningContent", "20")), entry("ContentPermission", "81", value("type", "View"), value("groupName", "staff"), ref("owningSet", "80")),
		page("21", "Edited"), entry("ContentPermissionSet", "82", ref("owningContent", "21")), entry("ContentPermission", "83", value("type", "Edit"), value("groupName", "staff"), ref("owningSet", "82")))
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "titles", rows(t, db, "SELECT left(title, 12) || ' ' || char_length(title) FROM pages ORDER BY title COLLATE \"C\""),
		"Bicycles 8\nBicycles (2) 12\nBig 3\nBroken 6\nEdited 6\nMarkup 6\nSame 4\nSame (2) 8\nSame (3) 8\nSeen 4\nUntitled 8\nüüüüüüüüüüüü 255")
	for _, want := range []string{"3  Pages that got another title", "1  Spaces that got an empty home page"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	equal(t, "home", rows(t, db, "SELECT p.title FROM spaces s JOIN pages p ON p.id = s.homepage_id"), "Bicycles (2)")
	document := func(title string) string {
		return rows(t, db, "SELECT document::text FROM page_versions WHERE title = '"+title+"'")
	}
	for _, want := range []string{"h1. <Old>", "hardBreak", "line", "next"} {
		if !strings.Contains(document("Markup"), want) {
			t.Errorf("%q is missing in %s", want, document("Markup"))
		}
	}
	equal(t, "kept whole", rows(t, db, "SELECT document #>> '{content,0,attrs,source}' FROM page_versions WHERE title = 'Broken'"), "<p><b>")
	equal(t, "big", len(rows(t, db, "SELECT document #>> '{content,0,attrs,source}' FROM page_versions WHERE title = 'Big'")), len(big))
	// Not even open to who wrote it.
	equal(t, "restricted", rows(t, db, "SELECT concat_ws(' ', title, restriction, u.name) FROM pages p JOIN users u ON u.id = p.owner_id WHERE restriction <> 'none' ORDER BY title"), "Edited edit Ada\nSeen view Ada")
}

func TestImportLabels(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	label := func(id, space, name string) string {
		return entry("Label", id, value("name", name), value("namespace", space))
	}
	on := func(id, label, content string) string {
		return entry("Labelling", id, ref("label", label), ref("content", content))
	}
	e := read(t, page("10", "Home", list("labellings", "95")), page("11", "Brakes"), old("21", "11", "1", "Brakes"),
		label("90", "global", "safety"), label("91", "global", "How to"), label("92", "my", "favourite"), label("93", "", " "),
		on("94", "90", "11"), entry("Labelling", "95", ref("label", "90")), on("96", "91", "11"), on("97", "92", "11"), on("98", "93", "11"),
		on("99", "90", "11"), on("100", "91", "21"), on("101", "90", "77"), on("102", "89", "11"))
	var report strings.Builder
	if err := e.Report(&report); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2  pages with labels", "1  Labels of something other than a page.", "1  Labels that only one person", "1  Labels that are empty", "1  Labels that are named"} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("%q is missing in\n%s", want, report.String())
		}
	}
	importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "labels", rows(t, db, "SELECT p.title || ' ' || l.name FROM page_labels l JOIN pages p ON p.id = l.page_id ORDER BY 1"), "Brakes how-to\nBrakes safety\nHome safety")
}

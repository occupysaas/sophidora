package confluence

import (
	"strings"
	"testing"
)

func granted(id, kind, person, group string) string {
	inside := []string{ref("space", "1"), value("type", kind)}
	if person != "" {
		inside = append(inside, ref("userSubject", person))
	}
	if group != "" {
		inside = append(inside, value("group", group))
	}
	return entry("SpacePermission", id, inside...)
}

func restricted(id, page, kind, person, group string) string {
	who := value("groupName", group)
	if person != "" {
		who = ref("userSubject", person)
	}
	return entry("ContentPermissionSet", "set"+id, ref("owningContent", page)) + entry("ContentPermission", id, value("type", kind), who, ref("owningSet", "set"+id))
}

const (
	permissionsSQL  = `SELECT coalesce(u.name, g.name, 'everyone') || ' ' || array_to_string(allows, ',') FROM space_permissions p LEFT JOIN users u ON u.id = p.user_id LEFT JOIN groups g ON g.id = p.group_id ORDER BY coalesce(u.name, g.name, 'everyone') COLLATE "C"`
	restrictionsSQL = `SELECT concat_ws(' ', p.title, p.restriction, coalesce(u.name, g.name), r.can_edit) FROM pages p LEFT JOIN page_restrictions r ON r.page_id = p.id LEFT JOIN users u ON u.id = r.user_id LEFT JOIN groups g ON g.id = r.group_id WHERE p.restriction <> 'none' ORDER BY 1`
)

func TestImportPermissions(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	if _, err := db.Exec(t.Context(), "INSERT INTO groups (name) VALUES ('Staff')"); err != nil {
		t.Fatal(err)
	}
	e := read(t, page("10", "Home"), user("u1", "mei"), user("u2", "kim"),
		granted("1", "VIEWSPACE", "u1", ""), granted("2", "EDITSPACE", "u1", ""), granted("3", "SETSPACEPERMISSIONS", "u1", ""), granted("4", "EXPORTSPACE", "u1", ""),
		granted("5", "COMMENT", "u2", ""), // without the one to see it
		granted("6", "VIEWSPACE", "", "staff"), granted("7", "REMOVEPAGE", "", "STAFF"), granted("8", "VIEWSPACE", "", "mechanics"), granted("9", "VIEWSPACE", "", ""),
		entry("SpacePermission", "11", ref("space", "1"), value("type", "VIEWSPACE"), value("allUsersSubject", "anonymous-users")))
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "permissions", rows(t, db, permissionsSQL), "Staff view,delete\neveryone view\nmechanics view\nmei view,create,edit,administer")
	equal(t, "nobody is in a new group", rows(t, db, "SELECT count(*)::text FROM group_members"), "0")
	for _, want := range []string{"1  Groups that are here already", "\"staff\"", "1  New groups.", "1  Permissions of a kind", "1  Permissions that don't say", "1  People and groups with permissions, but", "1  Spaces that were open without an account"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
}

// As an export of Confluence Cloud had them on 2026-12-29.
func TestImportPermissionsFromCloud(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	cloud := func(id, kind, all string, more ...string) string {
		return entry("SpacePermission", id, append([]string{plain("spaceId", "1"), value("type", kind), value("allUsersSubject", all)}, more...)...)
	}
	person := func(key, name string) string {
		return `<object class="ConfluenceUserImpl" package="x"><id name="key">` + key + `</id>` + value("name", name) + `</object>`
	}
	e := read(t, page("10", "Home"), person("u1", "mei@example.com"), person("u2", "0-1@connect.atlassian.com"),
		cloud("1", "VIEWSPACE", "", ref("userSubject", "u1")), cloud("2", "SETSPACEPERMISSIONS", "", ref("userSubject", "u1")),
		cloud("3", "VIEWSPACE", "", ref("userSubject", "u2")), cloud("4", "VIEWSPACE", "all-product-admins"),
		cloud("5", "VIEWSPACE", "all-licensed-users"), cloud("6", "COMMENT", "all-licensed-users"),
		cloud("7", "EDITSPACE", "all-licensed-users", value("active", "false")))
	equal(t, "address", e.People["u1"].Email+"|"+e.People["u2"].Email, "mei@example.com|")
	out := importAll(t, e, db, ImportOptions{Owner: owner})
	equal(t, "permissions", rows(t, db, permissionsSQL), "everyone view,comment\nmei view,administer")
	if strings.Contains(out, "without an account") || strings.Contains(out, "don't say for whom") {
		t.Errorf("wrong notes in\n%s", out)
	}
}

func TestImportRestrictions(t *testing.T) {
	t.Parallel()
	db, owner := owned(t)
	importAll(t, read(t, user("u1", "mei"), user("u2", "kim"),
		page("10", "Home"), page("11", "Edit"), page("12", "View"), page("13", "Both"), page("14", "Strange"), page("15", "Gone"),
		restricted("1", "11", "Edit", "u1", ""), restricted("2", "12", "View", "u1", ""), restricted("3", "12", "View", "", "staff"),
		restricted("4", "13", "View", "u1", ""), restricted("5", "13", "View", "u2", ""), restricted("6", "13", "Edit", "u2", ""), restricted("7", "13", "Edit", "", "staff"),
		restricted("8", "14", "Share", "u1", ""),
		// Someone of whom the export says nothing else.
		restricted("9", "15", "View", "u9", "")), db, ImportOptions{Owner: owner})
	equal(t, "restrictions", rows(t, db, restrictionsSQL),
		"Both view kim t\nBoth view mei f\nEdit edit mei t\nGone view u9 t\nStrange view\nView view mei t\nView view staff t")
	equal(t, "owner", rows(t, db, "SELECT DISTINCT u.name FROM pages p JOIN users u ON u.id = p.owner_id WHERE restriction <> 'none'"), "Ada")
}

// Whoever adds a column that names a person has to decide what matching does
// with it, and add it to become if an import can fill it.
func TestMatchingKnowsEveryColumn(t *testing.T) {
	t.Parallel()
	db, _ := owned(t)
	equal(t, "columns", rows(t, db, `SELECT c.conrelid::regclass || '.' || a.attname FROM pg_constraint c JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
		WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass ORDER BY 1`), strings.Join([]string{
		"api_tokens.user_id",                         // only accounts
		"attachment_versions.author_id",              // in become
		"comments.author_id", "comments.resolver_id", // in become
		"gidora_oauth_states.user_id",                    // only accounts
		"gidora_tokens.user_id",                          // only accounts
		"group_members.user_id",                          // the export doesn't have them
		"import_runs.owner_id", "import_runs.starter_id", // only accounts
		"imported_people.user_id",                              // in become
		"known_browsers.user_id",                               // only accounts
		"notifications.actor_id", "notifications.recipient_id", // imports tell nobody
		"oidc_links.user_id",        // only accounts
		"page_drafts.user_id",       // drafts aren't imported
		"page_properties.author_id", // in become
		"page_restrictions.user_id", "page_versions.author_id",
		"page_watches.user_id",              // only accounts
		"pages.author_id", "pages.owner_id", // in become
		"pages.removed_by", // only accounts
		"sessions.user_id", // only accounts
		"space_permissions.user_id",
		"space_watches.user_id",                // only accounts
		"spaces.author_id", "spaces.owner_id"}, // in become
		"\n"))
}

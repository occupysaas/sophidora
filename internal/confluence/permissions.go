package confluence

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// rightsOf says what a permission of Confluence allows here. The names are from
// https://developer.atlassian.com/server/confluence/remote-confluence-methods/.
// The others have nothing here that they could allow.
var rightsOf = map[string][]string{
	"VIEWSPACE":           {"view"},
	"EDITSPACE":           {"create", "edit"},
	"REMOVEPAGE":          {"delete"},
	"COMMENT":             {"comment"},
	"SETSPACEPERMISSIONS": {"administer"},
}

// permissions lets the people and groups of the export into the space. Those
// who couldn't see it there can't do anything here.
func (im *importer) permissions(ctx context.Context, s *Space) error {
	type subject struct {
		person, group string
		everyone      bool
		members       bool
	}
	var order []subject
	allowed := map[subject][]string{}
	for _, p := range s.Permissions {
		// Administrators see all spaces here anyway, and apps don't come along.
		if by := im.People[p.Person]; p.Administrators || by != nil && by.app() {
			continue
		}
		who := subject{p.Person, strings.ToLower(p.Group), p.Everyone, p.Members}
		if who == (subject{}) {
			im.note("Permissions that don't say for whom. They are left out.", p.Type)
			continue
		}
		rights := rightsOf[strings.ToUpper(p.Type)]
		if rights == nil {
			im.note("Permissions of a kind that Sophidora doesn't have. They are left out.", p.Type)
			continue
		}
		if allowed[who] == nil {
			order = append(order, who)
		}
		for _, right := range rights {
			if !slices.Contains(allowed[who], right) {
				allowed[who] = append(allowed[who], right)
			}
		}
	}
	for _, who := range order {
		rights := allowed[who]
		if !slices.Contains(rights, "view") {
			im.note("People and groups with permissions, but not the one to see the space. They get none.", s.Key)
			continue
		}
		person, group, err := im.subject(ctx, who.person, im.spelled(s, who.group))
		if err != nil {
			return err
		}
		if who.everyone {
			im.note("Spaces that were open without an account. Here, everyone who is signed in gets these permissions.", s.Key)
		}
		// Two people of the export can be one account here.
		_, err = im.tx.Exec(ctx, `INSERT INTO space_permissions AS p (space_id, user_id, group_id, allows) VALUES ($1, $2, $3, $4)
			ON CONFLICT (space_id, user_id, group_id) DO UPDATE SET allows = all_rights(p.allows, excluded.allows)`, im.space, person, group, rights)
		if err != nil {
			return err
		}
	}
	return nil
}

// spelled is the name of a group as the export writes it.
func (im *importer) spelled(s *Space, group string) string {
	for _, p := range s.Permissions {
		if strings.EqualFold(p.Group, group) {
			return p.Group
		}
	}
	return group
}

// subject returns the account or the group here. At most one of the names is set.
func (im *importer) subject(ctx context.Context, person, group string) (account *string, id *int64, err error) {
	switch {
	case person != "":
		found, err := im.account(ctx, person)
		return &found, nil, err
	case group != "":
		found, err := im.group(ctx, group)
		return nil, &found, err
	}
	return nil, nil, nil
}

// group finds the group with this name, or makes one without anybody in it. The
// export doesn't say who was in it.
func (im *importer) group(ctx context.Context, name string) (id int64, err error) {
	name = cut(strings.TrimSpace(name), maxName)
	key := strings.ToLower(name)
	if id, ok := im.groups[key]; ok {
		return id, nil
	}
	err = im.tx.QueryRow(ctx, "SELECT id FROM groups WHERE lower(name) = lower($1)", name).Scan(&id)
	if err == nil {
		im.note("Groups that are here already. Whoever is in them got what the group of the same name could do.", name)
	} else if errors.Is(err, pgx.ErrNoRows) {
		im.note("New groups. Nobody is in them yet, because the export doesn't say who was.", name)
		err = im.tx.QueryRow(ctx, "INSERT INTO groups (name) VALUES ($1) RETURNING id", name).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	im.groups[key] = id
	return id, nil
}

// limits says how a page was limited, and for whom. true is for those who
// could also edit it. A kind that we don't know closes the page.
func limits(p *Page) (level string, who map[Permission]bool) {
	view, edit := map[Permission]bool{}, map[Permission]bool{}
	level = "none"
	for _, r := range p.Restrictions {
		one := Permission{Person: r.Person, Group: r.Group}
		switch strings.ToLower(r.Type) {
		case "edit":
			edit[one] = true
			if level == "none" {
				level = "edit"
			}
		case "view":
			view[one] = true
			level = "view"
		default:
			level = "view"
		}
	}
	if level == "edit" {
		return level, edit
	}
	for one := range view {
		// Without a restriction for editing, whoever could see it could edit it.
		view[one] = len(edit) == 0 || edit[one]
	}
	return level, view
}

func (im *importer) restrict(ctx context.Context, page int64, p *Page, who map[Permission]bool) error {
	for _, r := range p.Restrictions {
		one := Permission{Person: r.Person, Group: r.Group}
		edits, listed := who[one]
		delete(who, one)
		if !listed || one == (Permission{}) {
			continue
		}
		person, group, err := im.subject(ctx, one.Person, one.Group)
		if err != nil {
			return err
		}
		im.batch.Queue(`INSERT INTO page_restrictions AS r (page_id, user_id, group_id, can_edit) VALUES ($1, $2, $3, $4)
			ON CONFLICT (page_id, user_id, group_id) DO UPDATE SET can_edit = r.can_edit OR excluded.can_edit`, page, person, group, edits)
	}
	return nil
}

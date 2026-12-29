// Package notifications tells people about pages that they watch and where they
// are mentioned, on the site and by email.
package notifications

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/links"
)

// Emails wait a little, so that one of them can say several things.
const (
	soon  = "interval '1 minute'"
	later = "interval '10 minutes'"
)

// event is what someone did on a page.
type event struct {
	actor string
	page  int64
	// comment is 0 if it isn't about one.
	comment int64
	// kind is what those who watch hear. If it's empty, only the mentioned hear of it.
	kind      string
	mentioned []string
}

// Published tells people about the newest version of a page, which must be
// locked. Whoever writes on a page watches it from then on. Of a minor edit, only
// the people it mentions hear.
func Published(ctx context.Context, tx pgx.Tx, actor string, page int64, minor bool) error {
	var version int
	// Most pages mention nobody. Then there is no need to read them.
	var now, before []byte
	err := tx.QueryRow(ctx, `SELECT p.version, CASE WHEN n.document::text LIKE '%"ri:user"%' THEN n.document::text END, CASE WHEN n.document::text LIKE '%"ri:user"%' THEN o.document::text END
		FROM pages p JOIN page_versions n ON n.page_id = p.id AND n.number = p.version LEFT JOIN page_versions o ON o.page_id = p.id AND o.number = p.version - 1
		WHERE p.id = $1`, page).Scan(&version, &now, &before)
	if err != nil {
		return err
	}
	e := event{actor: actor, page: page, kind: "edited"}
	if version == 1 {
		e.kind = "created"
	}
	if e.mentioned, err = links.Mentioned(ctx, tx, now, before); err != nil {
		return err
	}
	if minor {
		e.kind = ""
	}
	return e.send(ctx, tx)
}

// Copied is Published for a copy. It mentions nobody again.
func Copied(ctx context.Context, tx pgx.Tx, actor string, page int64) error {
	return event{actor: actor, page: page, kind: "created"}.send(ctx, tx)
}

// Commented tells people about a new comment.
func Commented(ctx context.Context, tx pgx.Tx, actor string, page, comment int64, document []byte) error {
	mentioned, err := links.Mentioned(ctx, tx, document, nil)
	if err != nil {
		return err
	}
	return event{actor, page, comment, "commented", mentioned}.send(ctx, tx)
}

// CommentEdited tells those whom the comment didn't mention before.
func CommentEdited(ctx context.Context, tx pgx.Tx, actor string, page, comment int64, document, before []byte) error {
	mentioned, err := links.Mentioned(ctx, tx, document, before)
	if err != nil || len(mentioned) == 0 {
		return err
	}
	return event{actor: actor, page: page, comment: comment, mentioned: mentioned}.send(ctx, tx)
}

func (e event) send(ctx context.Context, tx pgx.Tx) error {
	if e.kind != "" {
		if _, err := tx.Exec(ctx, "INSERT INTO page_watches (page_id, user_id, watching) VALUES ($1, $2, true) ON CONFLICT DO NOTHING", e.page, e.actor); err != nil {
			return err
		}
	}
	// Each person hears once, about the mention if there is one. An edit replaces
	// one by the same person that wasn't read yet, and isn't sent again by email.
	_, err := tx.Exec(ctx, `WITH picked AS (
			SELECT DISTINCT ON (u.id) u.id, c.kind, u.email_notifications AS email FROM (
				SELECT unnest($5::uuid[]) AS id, 'mentioned' AS kind, 1 AS rank
				UNION ALL SELECT user_id, $4, 2 FROM page_watches WHERE page_id = $2 AND watching AND $4 <> ''
				UNION ALL SELECT w.user_id, $4, 2 FROM space_watches w JOIN pages p ON p.space_id = w.space_id
					WHERE p.id = $2 AND $4 <> '' AND NOT EXISTS (SELECT FROM page_watches o WHERE o.page_id = $2 AND o.user_id = w.user_id AND NOT o.watching)) c
			JOIN users u ON u.id = c.id WHERE u.active AND u.id <> $1 AND sees_page(u.id, $2) ORDER BY u.id, c.rank),
		gone AS (
			DELETE FROM notifications n USING picked k WHERE n.recipient_id = k.id AND n.page_id = $2 AND n.read_at IS NULL
				AND (k.kind = 'edited' AND n.kind = 'edited' AND n.actor_id = $1 OR n.comment_id = $3)
			RETURNING n.recipient_id, n.email_at)
		INSERT INTO notifications (recipient_id, page_id, comment_id, kind, actor_id, email_at)
		SELECT k.id, $2, $3, k.kind, $1, CASE WHEN EXISTS (SELECT FROM gone g WHERE g.recipient_id = k.id) THEN (SELECT max(g.email_at) FROM gone g WHERE g.recipient_id = k.id)
			WHEN k.email THEN now() + CASE WHEN k.kind IN ('mentioned', 'commented') THEN `+soon+` ELSE `+later+` END END FROM picked k`,
		e.actor, e.page, optional(e.comment), e.kind, orEmpty(e.mentioned))
	return err
}

func optional(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/mail"
)

const (
	pause = 15 * time.Second
	// Older ones are only on the site.
	emailLife = "interval '1 day'"
	// Nobody reads older ones.
	life = "interval '90 days'"
	// mostShown is how many an email lists.
	mostShown = 50
)

// Emails sends what is due, and removes old notifications.
type Emails struct {
	DB *pgxpool.Pool
	// Mail is nil if email isn't set up.
	Mail *mail.Sender
	// Site is the public address without a final slash.
	Site string
}

// Run goes on until ctx ends. It finishes the email that it is sending.
func (e Emails) Run(ctx context.Context) {
	var cleaned time.Time
	for {
		if time.Since(cleaned) > time.Hour {
			if err := e.Clean(ctx); err != nil && ctx.Err() == nil {
				slog.Error("remove old notifications", "error", err)
			}
			cleaned = time.Now()
		}
		if e.Mail != nil {
			if err := e.SendDue(ctx); err != nil && ctx.Err() == nil {
				slog.Error("send emails", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// Clean removes old notifications. Emails that waited too long aren't sent, for
// example when email is set up later. It passes over what someone else has locked:
// waiting for several people's could stop a page from being saved.
func (e Emails) Clean(ctx context.Context) error {
	if _, err := e.DB.Exec(ctx, "UPDATE notifications SET email_at = NULL WHERE id IN (SELECT id FROM notifications WHERE email_at IS NOT NULL AND created_at < now() - "+emailLife+" FOR UPDATE SKIP LOCKED)"); err != nil {
		return err
	}
	_, err := e.DB.Exec(ctx, "DELETE FROM notifications WHERE id IN (SELECT id FROM notifications WHERE created_at < now() - "+life+" FOR UPDATE SKIP LOCKED)")
	return err
}

// SendDue sends until nothing is due. It stops if the mail server doesn't work,
// so that one failure doesn't become one for each email.
//
// From Gidora: what an email is about is taken first and given back if it fails.
// So nothing is sent twice, even if this ends or another server does the same.
func (e Emails) SendDue(ctx context.Context) error {
	for ctx.Err() == nil {
		// Stopping halfway would leave it unclear what was sent.
		whole := context.WithoutCancel(ctx)
		person, ids, attempts, err := e.claim(whole)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		m, err := e.message(whole, person, ids)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // read, or no longer theirs to see
		}
		if err == nil {
			err = e.Mail.Send(whole, m)
		}
		switch {
		case err == nil:
		case errors.Is(err, mail.ErrRefused), errors.Is(err, mail.ErrUnsure):
			slog.Warn("an email won't be tried again", "notification", ids[0], "error", err)
		default:
			_, failed := e.DB.Exec(whole, `UPDATE notifications SET email_at = now() + least(interval '1 minute' * power(5, $2::int - 1), interval '4 hours')
				WHERE id = ANY($1) AND email_at IS NULL AND read_at IS NULL`, ids, attempts)
			if failed != nil || !errors.Is(err, mail.ErrLater) {
				return errors.Join(err, failed)
			}
			slog.Warn("an email will be tried again", "notification", ids[0], "error", err)
		}
	}
	return ctx.Err()
}

// claim takes everything that one person waits for, if some of it is due.
func (e Emails) claim(ctx context.Context) (person string, ids []int64, attempts int, err error) {
	err = pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		ids, attempts = nil, 0
		// With the person locked, no other server takes the same.
		if err := tx.QueryRow(ctx, `SELECT u.id::text FROM notifications n JOIN users u ON u.id = n.recipient_id WHERE n.email_at <= now()
			ORDER BY n.email_at LIMIT 1 FOR NO KEY UPDATE OF u SKIP LOCKED`).Scan(&person); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "UPDATE notifications SET email_at = NULL, email_attempts = email_attempts + 1 WHERE recipient_id = $1 AND email_at <= now() + "+later+" RETURNING id, email_attempts", person)
		if err != nil {
			return err
		}
		var id int64
		var tried int
		if _, err = pgx.ForEachRow(rows, []any{&id, &tried}, func() error {
			ids, attempts = append(ids, id), max(attempts, tried)
			return nil
		}); err == nil && len(ids) == 0 {
			return pgx.ErrNoRows // another server was faster
		}
		return err
	})
	return person, ids, attempts, err
}

func (e Emails) message(ctx context.Context, person string, ids []int64) (m mail.Message, err error) {
	rows, err := e.DB.Query(ctx, `SELECT u.email, coalesce(u.language, ''), u.email_stop, count(*) OVER (), n.id, n.kind, n.page_id, n.comment_id, a.name, p.title
		FROM notifications n JOIN users u ON u.id = n.recipient_id JOIN users a ON a.id = n.actor_id JOIN pages p ON p.id = n.page_id
		WHERE n.id = ANY($1) AND n.recipient_id = $2 AND n.read_at IS NULL AND n.created_at > now() - `+emailLife+`
			AND u.active AND u.email IS NOT NULL AND u.email_notifications AND p.status = 'current' AND sees_page(u.id, p.id)
		ORDER BY n.id DESC LIMIT $3`, ids, person, mostShown)
	if err != nil {
		return m, err
	}
	var stop, kind, actor, title string
	var total int
	var id, page, first int64
	var comment *int64
	if _, err = pgx.ForEachRow(rows, []any{&m.To, &m.Language, &stop, &total, &id, &kind, &page, &comment, &actor, &title}, func() error {
		link := e.Site + "/pages/" + strconv.FormatInt(page, 10)
		if comment != nil {
			link += "?comment=" + strconv.FormatInt(*comment, 10)
		}
		if first == 0 {
			first = id
			m.Thread = fmt.Sprintf("page-%d", page)
		}
		m.Items = append(m.Items, mail.Item{Text: mail.Phrase{Key: "notification." + kind, Values: map[string]string{"actor": actor}}, Title: title, Link: link})
		return nil
	}); err != nil {
		return m, err
	}
	if len(m.Items) == 0 {
		return m, pgx.ErrNoRows
	}
	m.ID = fmt.Sprintf("notification-%d", first)
	m.Note = mail.Phrase{Key: "email.why"}
	m.Stop = e.Site + "/email/stop/" + stop
	if total == 1 {
		one := m.Items[0]
		m.Items = nil
		m.Subject, m.Title, m.Text, m.Link, m.Button = one.Title, one.Title, one.Text, one.Link, mail.Phrase{Key: "email.openPage"}
		return m, nil
	}
	m.Thread = ""
	m.Text = mail.Phrase{Key: "email.news", Values: map[string]string{"count": strconv.Itoa(total)}}
	m.Link, m.Button = e.Site+"/notifications", mail.Phrase{Key: "email.openAll"}
	return m, nil
}

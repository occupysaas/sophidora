package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/occupysaas/sophidora/internal/mail"
	"github.com/occupysaas/sophidora/internal/mail/mailtest"
	"github.com/occupysaas/sophidora/internal/notifications"
)

const ownNotifications = "/api/sophidora/1/notifications"

// told writes what someone hasn't read yet, newest first.
func (c *client) told() string {
	c.site.t.Helper()
	all := []string{}
	for _, r := range c.want(200, "GET", ownNotifications+"?unread=true", "").at("results").([]any) {
		n := r.(map[string]any)
		all = append(all, fmt.Sprintf("%v %v %v", n["actorName"], n["kind"], n["title"]))
	}
	equal(c.site.t, "count", int(c.want(200, "GET", ownNotifications+"/count", "").at("unread").(float64)), len(all))
	return strings.Join(all, ", ")
}

func (c *client) readAll() {
	c.site.t.Helper()
	c.want(204, "POST", ownNotifications+"/read", `{"through":"999999999"}`)
}

func (c *client) says(page, storage string) {
	c.site.t.Helper()
	c.want(201, "POST", ownPages+page+"/comments", `{"kind":"footer","document":{"type":"doc","content":[{"type":"paragraph","content":[`+storage+`]}]}}`)
}

const hello = `{"type":"text","text":"Hello"}`

func mentionOf(id string) string {
	return `{"type":"resourceLink","attrs":{"resource":{"name":"ri:user","attrs":{"ri:account-id":"` + id + `"}}}}`
}

func TestNotifications(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := s.addUser("kim@example.com", "Kim Lind", false)
	mei, ada, kim := s.signIn("mei@example.com"), s.signIn("ada@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	brakes := mei.addPage(work, "", "Brakes")
	equal(t, "nobody watches", kim.told()+ada.told(), "")

	// Whoever writes on a page watches it. Nobody hears of what they did themselves.
	ada.says(brakes, hello)
	equal(t, "the author", mei.told(), "Ada Bello commented Brakes")
	kim.save(200, brakes, 1, "Brakes", "one")
	kim.save(200, brakes, 2, "Brakes", "two")
	equal(t, "edits by one person are one", mei.told(), "Kim Lind edited Brakes, Ada Bello commented Brakes")
	equal(t, "whoever commented", ada.told(), "Kim Lind edited Brakes")
	equal(t, "not oneself", kim.told(), "")
	ada.want(204, "POST", ownNotifications+"/read", `{"pageId":"`+brakes+`"}`)
	equal(t, "read", ada.told(), "")

	// Stopping holds, also after writing again.
	ada.want(200, "PUT", ownPages+brakes+"/watch", `{"watching":false}`)
	ada.says(brakes, hello)
	kim.save(200, brakes, 3, "Brakes", "three")
	equal(t, "stopped", fmt.Sprint(ada.told(), ada.want(200, "GET", ownPages+brakes+"/watch", "").at("watching")), "false")

	// A space.
	ada.want(200, "PUT", ownSpaces+work+"/watch", `{"watching":true}`)
	tyres := mei.addPage(work, "", "Tyres")
	kim.save(200, brakes, 4, "Brakes", "four")
	equal(t, "new pages, but not the one that was stopped", ada.told(), "Mei Tanaka created Tyres")
	equal(t, "watching", ada.want(200, "GET", ownPages+tyres+"/watch", "").at("watching"), any(true))
	ada.want(200, "PUT", ownSpaces+work+"/watch", `{"watching":false}`)
	ada.readAll()

	// A minor edit tells only whoever it mentions.
	kim.readAll()
	minor := func(number int, text string) {
		mei.want(200, "PUT", "/wiki/api/v2/pages/"+brakes, fmt.Sprintf(`{"id":%q,"status":"current","title":"Brakes","body":{"representation":"storage","value":%q},"version":{"number":%d,"minorEdit":true,"message":null,"createdAt":null,"authorId":null}}`, brakes, text, number))
	}
	minor(6, "<p>six</p>")
	equal(t, "a minor edit", kim.told(), "")
	minor(7, `<p><ac:link><ri:user ri:account-id="`+strings.ReplaceAll(kimID, "-", "")+`" /></ac:link></p>`)
	equal(t, "a mention in one", kim.told(), "Mei Tanaka mentioned Brakes")
	equal(t, "shown", mei.want(200, "GET", "/wiki/api/v2/pages/"+brakes+"/versions?limit=1", "").at("results", 0, "minorEdit"), any(true))
	mei.want(400, "PUT", "/wiki/api/v2/pages/"+brakes, `{"id":"`+brakes+`","status":"current","title":"Brakes","body":{"representation":"storage","value":""},"version":{"number":8,"createdAt":"2020-01-01T00:00:00Z"}}`)

	// Mentions.
	kim.readAll()
	mei.says(tyres, mentionOf(strings.ReplaceAll(kimID, "-", "")))
	equal(t, "in a comment", kim.told(), "Mei Tanaka mentioned Tyres")
	kim.readAll()
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[` + mentionOf(strings.ReplaceAll(kimID, "-", "")) + `]}]}`
	mei.want(200, "PUT", ownPages+tyres+"/document", `{"basedOn":1,"title":"Tyres","document":`+doc+`}`)
	equal(t, "on a page", kim.told(), "Mei Tanaka mentioned Tyres")
	kim.readAll()
	mei.want(200, "PUT", ownPages+tyres+"/document", `{"basedOn":2,"title":"Tyres 2","document":`+doc+`}`)
	mei.want(201, "POST", ownPages+tyres+"/copy", `{"title":"Copy"}`)
	equal(t, "only once", kim.told(), "")

	mei.want(400, "POST", ownNotifications+"/read", `{}`)
	mei.want(400, "PUT", "/api/sophidora/1/notification-settings", `{"language":"xx"}`)
	r := mei.want(200, "GET", ownNotifications+"?limit=1", "")
	r = mei.want(200, "GET", r.at("_links", "next").(string), "")
	equal(t, "the next one", len(r.at("results").([]any)), 1)
}

func TestNotificationsKeepSecrets(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	kimID := strings.ReplaceAll(s.addUser("kim@example.com", "Kim Lind", false), "-", "")
	mei, kim := s.signIn("mei@example.com"), s.signIn("kim@example.com")
	work := mei.addSpace("WORK", "Workshop")
	plan := mei.addPage(work, "", "Plan")
	secret := mei.addPage(work, plan, "Secret")
	kim.want(200, "PUT", ownPages+secret+"/watch", `{"watching":true}`)
	mei.save(200, secret, 1, "Secret", "one")
	equal(t, "before", kim.told(), "Mei Tanaka edited Secret")
	mei.restrict(plan, "view")
	equal(t, "what was told is gone", kim.told(), "")
	mei.says(secret, mentionOf(kimID))
	mei.save(200, secret, 2, "Merger", "two")
	kim.want(404, "GET", ownPages+secret+"/watch", "")
	var n int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM notifications WHERE recipient_id = $1", kimID).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d notifications, %v", n, err)
	}
	// The two rules for access say the same.
	if err := s.db.QueryRow(t.Context(), `SELECT count(*) FROM users u, pages p WHERE sees_page(u.id, p.id) <> (p.space_id IN (SELECT spaces_allowing(u.id, 'view')) AND p.id NOT IN (SELECT hidden_pages(u.id)))`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d differences, %v", n, err)
	}
}

func TestEmails(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	server := mailtest.New(t)
	post, err := mail.New(mail.Config{Addr: server.Addr, From: "Sophidora <wiki@example.com>", TLS: "off"}, "https://wiki.example.com")
	if err != nil {
		t.Fatal(err)
	}
	emails := notifications.Emails{DB: s.db, Mail: post, Site: "https://wiki.example.com"}
	send := func(want int) string {
		t.Helper()
		s.exec("UPDATE notifications SET email_at = now() WHERE email_at IS NOT NULL")
		before := len(server.Messages())
		if err := emails.SendDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		all := server.Messages()[before:]
		equal(t, "emails", len(all), want)
		if want == 0 {
			return ""
		}
		_, text, page := mailtest.Read(t, all[0].Data)
		if !strings.Contains(page, "/email/stop/") {
			t.Error("no way to stop them in the HTML")
		}
		return all[0].To + " " + text
	}
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	work := mei.addSpace("WORK", "Workshop")
	brakes := mei.addPage(work, "", "Brakes")
	ada.says(brakes, hello)
	if err := emails.SendDue(t.Context()); err != nil || len(server.Messages()) != 0 {
		t.Errorf("it doesn't wait: %v", err)
	}
	text := send(1)
	for _, part := range []string{"mei@example.com", "Ada Bello commented on a page", "Brakes", "https://wiki.example.com/pages/" + brakes + "?comment=", "https://wiki.example.com/email/stop/"} {
		if !strings.Contains(text, part) {
			t.Errorf("no %q in %s", part, text)
		}
	}
	if strings.Contains(text, "Hello") {
		t.Error("what people wrote is in the email")
	}
	send(0)
	// Several in one, in the reader's language.
	mei.want(200, "PUT", "/api/sophidora/1/notification-settings", `{"language":"de"}`)
	ada.says(brakes, hello)
	ada.save(200, brakes, 1, "Brakes", "one")
	if text = send(1); !strings.Contains(text, "Neue Benachrichtigungen: 2") || !strings.Contains(text, "Ada Bello hat eine Seite geändert") {
		t.Error(text)
	}
	ada.save(200, brakes, 2, "Brakes", "two")
	send(0) // the edit before wasn't read yet
	// Not what was read, or can't be seen any more.
	ada.says(brakes, hello)
	mei.readAll()
	send(0)
	ada.want(200, "PUT", ownPages+brakes+"/watch", `{"watching":true}`)
	mei.save(200, brakes, 3, "Brakes", "three")
	s.exec("UPDATE users SET administrator = false")
	mei.restrict(brakes, "view")
	send(0)
	// The server is busy, and then it works.
	mei.restrict(brakes, "none")
	mei.says(brakes, hello)
	server.Answer(".", "451 later")
	send(0)
	server.Answer(".", "ok")
	send(1)
	_, token, _ := strings.Cut(text, "/email/stop/")
	token = token[:64]
	s.anonymous().want(404, "POST", "/email/stop/x", "")
	s.anonymous().want(204, "POST", "/email/stop/"+token, "")
	equal(t, "off", mei.want(200, "GET", "/api/sophidora/1/notification-settings", "").at("email"), any(false))
	ada.says(brakes, hello)
	send(0)
	s.exec("UPDATE notifications SET created_at = now() - interval '2 days', email_at = now()")
	s.exec("UPDATE notifications SET created_at = now() - interval '91 days' WHERE id = (SELECT min(id) FROM notifications)")
	var before, after, waiting int
	count := func(sql string, to *int) {
		if err := s.db.QueryRow(t.Context(), sql).Scan(to); err != nil {
			t.Fatal(err)
		}
	}
	count("SELECT count(*) FROM notifications", &before)
	if err := emails.Clean(t.Context()); err != nil {
		t.Fatal(err)
	}
	count("SELECT count(*) FROM notifications", &after)
	count("SELECT count(*) FROM notifications WHERE email_at IS NOT NULL", &waiting)
	equal(t, "cleaned", fmt.Sprintf("%d, %d", before-after, waiting), "1, 0")
}

package mail

import (
	"errors"
	"mime"
	"strings"
	"testing"

	"github.com/occupysaas/sophidora/internal/mail/mailtest"
)

func sender(t *testing.T, addr string) *Sender {
	t.Helper()
	s, err := New(Config{Addr: addr, From: "Sophidora <sophidora@example.com>", TLS: "off"}, "https://sophidora.example.com")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSend(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	summary := strings.Repeat("Größe ", 40) + "<b>\r\nBcc: eve@example.com"
	err := sender(t, server.Addr).Send(t.Context(), Message{
		To: "mei@example.com", Language: "fr", Subject: "[DEMO-1] " + summary, Title: "DEMO-1 " + summary,
		Text: Phrase{Key: "oidc.signIn", Values: map[string]string{"name": "Ada <i>\nBello"}},
		Link: "https://sophidora.example.com/browse/DEMO-1", Button: Phrase{Key: "email.open"},
		ID: "one", Thread: "issue-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := server.Messages()
	if len(got) != 1 || got[0].From != "sophidora@example.com" || got[0].To != "mei@example.com" {
		t.Fatalf("the server got %+v", got)
	}
	for line := range strings.SplitSeq(got[0].Data, "\r\n") {
		if len(line) > 100 && !strings.HasPrefix(line, "Content-Type") {
			t.Errorf("a line has %d characters", len(line))
		}
	}
	header, text, page := mailtest.Read(t, got[0].Data)
	subject, err := new(mime.WordDecoder).DecodeHeader(header.Get("Subject"))
	if err != nil || !strings.HasPrefix(subject, "[DEMO-1] Größe") || !strings.HasSuffix(subject, "<b>  Bcc: eve@example.com") {
		t.Errorf("subject = %q, %v", subject, err)
	}
	for name, want := range map[string]string{
		"Bcc": "", "Message-Id": "<one@sophidora.example.com>", "References": "<issue-1@sophidora.example.com>",
	} {
		if header.Get(name) != want {
			t.Errorf("%s = %q, want %q", name, header.Get(name), want)
		}
	}
	if !strings.Contains(text, "Ada <i> Bello") || !strings.Contains(text, "/browse/DEMO-1") {
		t.Errorf("text = %q", text)
	}
	if !strings.Contains(page, `lang="fr" dir="ltr"`) || !strings.Contains(page, "<bdi>Ada &lt;i&gt; Bello</bdi>") || strings.Contains(page, "<b>") {
		t.Errorf("page = %q", page)
	}
}

func TestHebrewAndUnknownLanguages(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	s := sender(t, server.Addr)
	for _, language := range []string{"he", "xx"} {
		if err := s.Send(t.Context(), Message{To: "a@example.com", Language: language,
			Text: Phrase{Key: "oidc.signIn", Values: map[string]string{"name": "Ada"}}}); err != nil {
			t.Fatal(err)
		}
	}
	_, text, page := mailtest.Read(t, server.Messages()[0].Data)
	if !strings.Contains(text, "\u2068Ada\u2069") || !strings.Contains(page, `lang="he" dir="rtl"`) {
		t.Errorf("Hebrew gave %q and %q", text, page)
	}
	_, text, page = mailtest.Read(t, server.Messages()[1].Data)
	if !strings.HasPrefix(text, "Sign in with Ada") || !strings.Contains(page, `lang="en" dir="ltr"`) {
		t.Errorf("an unknown language gave %q and %q", text, page)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*mailtest.Server)
		want  error // nil for one that may be tried again
	}{
		{"unknown address", func(s *mailtest.Server) { s.Answer("RCPT", "550 no such person") }, ErrRefused},
		{"busy", func(s *mailtest.Server) { s.Answer("RCPT", "451 later") }, nil},
		{"message refused", func(s *mailtest.Server) { s.Answer(".", "554 spam") }, ErrRefused},
		{"message later", func(s *mailtest.Server) { s.Answer(".", "452 full") }, nil},
		{"hangs up after the message", func(s *mailtest.Server) { s.Answer(".", "") }, ErrUnsure},
		{"hangs up before the message", func(s *mailtest.Server) { s.Answer("DATA", "") }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := mailtest.New(t)
			tt.setup(server)
			err := sender(t, server.Addr).Send(t.Context(), Message{To: "a@example.com", Text: Phrase{Key: "email.test"}})
			if err == nil || errors.Is(err, ErrRefused) != (tt.want == ErrRefused) || errors.Is(err, ErrUnsure) != (tt.want == ErrUnsure) {
				t.Errorf("Send = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNeedsTLS(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	s, err := New(Config{Addr: server.Addr, From: "a@example.com", Username: "a", Password: "secret"}, "https://sophidora.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), Message{To: "a@example.com", Text: Phrase{Key: "email.test"}}); err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Errorf("Send = %v, want an error about TLS", err)
	}
	if len(server.Messages()) != 0 {
		t.Error("it was sent without TLS")
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	const site = "https://sophidora.example.com"
	good := Config{Addr: "smtp.example.com:587", From: "a@example.com"}
	if s, err := New(Config{}, ""); s != nil || err != nil {
		t.Errorf("no settings gave %v, %v", s, err)
	}
	if _, err := New(good, site); err != nil {
		t.Error(err)
	}
	tests := []struct {
		name, site, want string
		change           func(*Config)
	}{
		{"no address", site, "SOPHIDORA_SMTP_ADDR", func(c *Config) { c.Addr = "" }},
		{"no port", site, "SOPHIDORA_SMTP_ADDR", func(c *Config) { c.Addr = "smtp.example.com" }},
		{"no sender", site, "SOPHIDORA_SMTP_FROM", func(c *Config) { c.From = "" }},
		{"no password", site, "SOPHIDORA_SMTP_PASSWORD", func(c *Config) { c.Username = "a" }},
		{"other TLS", site, "SOPHIDORA_SMTP_TLS", func(c *Config) { c.TLS = "no" }},
		{"no site", "", "SOPHIDORA_URL", func(*Config) {}},
	}
	for _, tt := range tests {
		c := good
		tt.change(&c)
		if _, err := New(c, tt.site); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: New = %v, want an error about %s", tt.name, err, tt.want)
		}
	}
}

// Without a quote, an email is what it was before emails could have one.
func TestWithoutQuote(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	if err := sender(t, server.Addr).Send(t.Context(), Message{
		To: "mei@example.com", Language: "en", Subject: "[DEMO-1] Broken", Title: "DEMO-1 Broken",
		Text: Phrase{Key: "oidc.signIn", Values: map[string]string{"name": "Ada"}},
		Link: "https://sophidora.example.com/browse/DEMO-1", Button: Phrase{Key: "email.open"},
		Note: Phrase{Key: "oidc.signIn", Values: map[string]string{"name": "Bo"}},
	}); err != nil {
		t.Fatal(err)
	}
	_, text, page := mailtest.Read(t, server.Messages()[0].Data)
	const wantText = "Sign in with Ada\n\nDEMO-1 Broken\n\nOpen Sophidora\nhttps://sophidora.example.com/browse/DEMO-1\n\n" +
		"Sign in with Bo\n"
	const wantPage = `<!DOCTYPE html>
<html lang="en" dir="ltr">
<head><meta charset="utf-8"><meta name="color-scheme" content="light dark"><title>[DEMO-1] Broken</title></head>
<body style="margin:24px;max-width:560px;font-family:sans-serif;font-size:16px;line-height:1.5">
<p>Sign in with <bdi>Ada</bdi></p>
<p style="font-size:18px;font-weight:bold"><bdi>DEMO-1 Broken</bdi></p>
<p><a href="https://sophidora.example.com/browse/DEMO-1" style="display:inline-block;padding:12px 20px;background:#a50e13;color:#ffffff;font-weight:bold;text-decoration:none">Open Sophidora</a></p>
<p style="font-size:14px">Sign in with <bdi>Bo</bdi></p>
</body>
</html>
`
	if text != wantText {
		t.Errorf("text = %q, want %q", text, wantText)
	}
	if page != wantPage {
		t.Errorf("page = %q, want %q", page, wantPage)
	}
}

func TestQuote(t *testing.T) {
	t.Parallel()
	server := mailtest.New(t)
	// The last line is Hebrew, with markup that must not work and a space at its end.
	said := "Two < three & so on\n\n  - <b>\u05e9\u05dc\u05d5\u05dd</b> "
	if err := sender(t, server.Addr).Send(t.Context(), Message{
		To: "mei@example.com", Language: "en", Subject: "[DEMO-1] Broken", Title: "DEMO-1 Broken",
		Text: Phrase{Key: "oidc.signIn", Values: map[string]string{"name": "Ada"}}, Quote: said,
		Link: "https://sophidora.example.com/browse/DEMO-1", Button: Phrase{Key: "email.open"},
	}); err != nil {
		t.Fatal(err)
	}
	_, text, page := mailtest.Read(t, server.Messages()[0].Data)
	// Under the line that says who did what, and marked as someone's words.
	if want := "Sign in with Ada\n\n> Two < three & so on\n>\n>   - <b>\u05e9\u05dc\u05d5\u05dd</b>\n\nDEMO-1 Broken\n\n"; !strings.HasPrefix(text, want) {
		t.Errorf("text = %q, want it to start with %q", text, want)
	}
	for _, want := range []string{
		"<p>Sign in with <bdi>Ada</bdi></p>\n<blockquote dir=\"auto\" style=\"",
		"\">Two &lt; three &amp; so on<br><br>  - &lt;b&gt;\u05e9\u05dc\u05d5\u05dd&lt;/b&gt; </blockquote>\n<p style=\"font-size:18px;font-weight:bold\"><bdi>DEMO-1 Broken</bdi></p>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %q in %q", want, page)
		}
	}
	if strings.Contains(page, "<b>") || strings.Count(page, "<blockquote") != 1 {
		t.Errorf("page = %q", page)
	}
}

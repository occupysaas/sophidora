// Command sophidora runs the Sophidora server and manages its accounts.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	netmail "net/mail"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/attachments"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/confluence"
	"github.com/occupysaas/sophidora/internal/gidora"
	"github.com/occupysaas/sophidora/internal/mail"
	"github.com/occupysaas/sophidora/internal/notifications"
	"github.com/occupysaas/sophidora/internal/s3"
	"github.com/occupysaas/sophidora/internal/search"
	"github.com/occupysaas/sophidora/internal/server"
	"github.com/occupysaas/sophidora/internal/store"
	"github.com/occupysaas/sophidora/web"
	"golang.org/x/term"
)

// version is set by the Dockerfile.
var version = "dev"

const usage = `Usage:
  sophidora                                      run the server
  sophidora add-user -email ADDRESS -name NAME [-admin] [-no-password]
                                                 add an account; asks for the password.
                                                 -no-password is for single sign-on only
  sophidora set-password -email ADDRESS [-revoke-tokens]
                                                 replace a password, and sign the person out everywhere.
                                                 -revoke-tokens also ends their API tokens
  sophidora deactivate-user -email ADDRESS       lock someone out who leaves: ends their sessions and API
                                                 tokens. Their pages stay
  sophidora activate-user -email ADDRESS         let them sign in again
  sophidora test-email -to ADDRESS               send a message, to check the settings for email
  sophidora check-export -file EXPORT.zip        say what is in an XML export of Confluence, and what Sophidora
                                                 can't take over. Needs no database and changes nothing
  sophidora import -file EXPORT.zip -owner ADDRESS [-versions NUMBER]
                                                 copy the spaces of such an export, with their pages. They belong
                                                 to the account -owner. The groups of the export get what they
                                                 could do there, also those that exist here. -versions limits how many versions of
                                                 each page to bring, from the newest; without it, all.
                                                 Can run again: what is there already is left alone
  sophidora version                              print the version
  sophidora help                                 print this text

Settings, from the environment:
  SOPHIDORA_DATABASE_URL        the PostgreSQL database, version 18 or later
  SOPHIDORA_ADDR                the address to listen on, 127.0.0.1:8080 by default
  SOPHIDORA_URL                 the site's public address, needed behind a proxy, for HTTPS, email or
                                OpenID Connect
  SOPHIDORA_PROXIES             networks of your proxies, such as 172.18.0.0/16. Their X-Forwarded-For
                                header says where a request comes from, which limits sign-in attempts
  SOPHIDORA_OIDC_ISSUER         provider URL, paired with SOPHIDORA_OIDC_CLIENT_ID
  SOPHIDORA_OIDC_CLIENT_ID      registered client ID
  SOPHIDORA_OIDC_CLIENT_SECRET  leave empty for a public client
  SOPHIDORA_OIDC_NAME           the provider's name, for the button
  SOPHIDORA_OIDC_SIGN_OUT       true to go on to the provider after signing out, to sign out there too
  SOPHIDORA_GIDORA_URL          base URL of the Gidora server for live issue links and search blocks
  SOPHIDORA_GIDORA_CLIENT_ID    confidential OAuth client ID registered in Gidora
  SOPHIDORA_GIDORA_CLIENT_SECRET confidential OAuth client secret registered in Gidora
  SOPHIDORA_GIDORA_TOKEN_KEY    32-byte hex or base64 key for encrypting stored Gidora OAuth tokens
  SOPHIDORA_FILE_MB             largest file on a page in MiB, 100 by default; 0 turns files off
  SOPHIDORA_S3_URL              address of a bucket for files, such as https://s3.example.com/bucket or
                                https://bucket.s3.example.com. Without it, they stay in the database
  SOPHIDORA_S3_REGION           region of the bucket
  SOPHIDORA_S3_ACCESS_KEY       access key for the bucket
  SOPHIDORA_S3_SECRET_KEY       secret key for the bucket
  SOPHIDORA_S3_KEEP_DAYS        days to keep a file that nothing uses any more, 7 by default
  SOPHIDORA_IMPORT_DIR          folder with exports of Confluence. Administrators can then import them on the
                                site, and upload more
  SOPHIDORA_IMPORT_MB           largest export to upload in MiB, 2048 by default; 0 turns uploads off
  SOPHIDORA_SMTP_ADDR           mail server, such as smtp.example.com:587, for sending email
  SOPHIDORA_SMTP_FROM           sender, such as Sophidora <sophidora@example.com>
  SOPHIDORA_SMTP_USERNAME       leave empty if the server needs no sign-in
  SOPHIDORA_SMTP_PASSWORD       paired with SOPHIDORA_SMTP_USERNAME
  SOPHIDORA_SMTP_TLS            off for a server on a private network without TLS
  SOPHIDORA_SMTP_OAUTH_TOKEN_URL      token endpoint for sign-in with OAuth, such as https://login.example.com/oauth/token
  SOPHIDORA_SMTP_OAUTH_CLIENT_ID      client ID at the token endpoint, with the secret below
  SOPHIDORA_SMTP_OAUTH_CLIENT_SECRET  client secret at the token endpoint
  SOPHIDORA_SMTP_OAUTH_SCOPES         scopes to ask for, separated by spaces
  SOPHIDORA_SMTP_OAUTH_REFRESH_TOKEN  refresh token, when one was got elsewhere; without it the client
                                      credentials grant is used
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 0:
		err = run(ctx, func(string) {})
	case args[0] == "add-user":
		err = addUser(ctx, args[1:], os.Stdin, os.Stdout)
	case args[0] == "set-password":
		err = setPassword(ctx, args[1:], os.Stdin, os.Stdout)
	case args[0] == "deactivate-user", args[0] == "activate-user":
		err = setActive(ctx, args[0], args[1:], os.Stdout)
	case args[0] == "test-email":
		err = testEmail(ctx, args[1:], os.Stdout)
	case args[0] == "check-export":
		err = checkExport(args[1:], os.Stdout)
	case args[0] == "import":
		err = importExport(ctx, args[1:], os.Stdout)
	case args[0] == "version":
		fmt.Println(version)
	case args[0] == "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		slog.Error("sophidora stopped", "error", err)
		os.Exit(1)
	}
}

func openStore(ctx context.Context) (*pgxpool.Pool, error) {
	address := os.Getenv("SOPHIDORA_DATABASE_URL")
	if address == "" {
		return nil, errors.New("set SOPHIDORA_DATABASE_URL to a PostgreSQL database, such as postgres://user:password@localhost:5432/sophidora")
	}
	return store.Open(ctx, address)
}

// siteURL checks SOPHIDORA_URL.
func siteURL() (string, error) {
	text := strings.TrimSuffix(os.Getenv("SOPHIDORA_URL"), "/")
	if text == "" {
		return "", nil
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || text != u.Scheme+"://"+u.Host {
		return "", errors.New("SOPHIDORA_URL must look like https://sophidora.example.com, without a path")
	}
	return text, nil
}

// unencrypted says whether passwords leave the computer without HTTPS.
func unencrypted(site string) bool {
	u, err := url.Parse(site)
	if err != nil || u.Scheme != "http" {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Hostname() != "localhost" && (err != nil || !ip.IsLoopback())
}

// proxies reads SOPHIDORA_PROXIES.
func proxies() ([]netip.Prefix, error) {
	var all []netip.Prefix
	for _, text := range strings.FieldsFunc(os.Getenv("SOPHIDORA_PROXIES"), func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := netip.ParsePrefix(text)
		if err != nil {
			return nil, errors.New("SOPHIDORA_PROXIES must list networks, such as 172.18.0.0/16,fd00:1::/64")
		}
		all = append(all, p.Masked())
	}
	return all, nil
}

func provider() (auth.OIDCConfig, error) {
	c := auth.OIDCConfig{
		Issuer:       os.Getenv("SOPHIDORA_OIDC_ISSUER"),
		ClientID:     os.Getenv("SOPHIDORA_OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("SOPHIDORA_OIDC_CLIENT_SECRET"),
		Name:         os.Getenv("SOPHIDORA_OIDC_NAME"),
	}
	switch os.Getenv("SOPHIDORA_OIDC_SIGN_OUT") {
	case "", "false":
	case "true":
		c.SignOut = true
	default:
		return c, errors.New("SOPHIDORA_OIDC_SIGN_OUT must be true or false")
	}
	return c, nil
}

func gidoraConfig() (gidora.Config, error) {
	c := gidora.Config{
		URL:          os.Getenv("SOPHIDORA_GIDORA_URL"),
		ClientID:     os.Getenv("SOPHIDORA_GIDORA_CLIENT_ID"),
		ClientSecret: os.Getenv("SOPHIDORA_GIDORA_CLIENT_SECRET"),
	}
	if rawKey := strings.TrimSpace(os.Getenv("SOPHIDORA_GIDORA_TOKEN_KEY")); rawKey != "" {
		key, err := gidora.ParseKey(rawKey)
		if err != nil {
			return c, err
		}
		c.TokenKey = key
		c.HasTokenKey = true
	}
	return c, nil
}

func sender(site string) (*mail.Sender, error) {
	return mail.New(mail.Config{
		Addr:     os.Getenv("SOPHIDORA_SMTP_ADDR"),
		From:     os.Getenv("SOPHIDORA_SMTP_FROM"),
		Username: os.Getenv("SOPHIDORA_SMTP_USERNAME"),
		Password: os.Getenv("SOPHIDORA_SMTP_PASSWORD"),
		TLS:      os.Getenv("SOPHIDORA_SMTP_TLS"),
		OAuth: mail.OAuth{
			TokenURL:     os.Getenv("SOPHIDORA_SMTP_OAUTH_TOKEN_URL"),
			ClientID:     os.Getenv("SOPHIDORA_SMTP_OAUTH_CLIENT_ID"),
			ClientSecret: os.Getenv("SOPHIDORA_SMTP_OAUTH_CLIENT_SECRET"),
			Scopes:       strings.Fields(os.Getenv("SOPHIDORA_SMTP_OAUTH_SCOPES")),
			RefreshToken: os.Getenv("SOPHIDORA_SMTP_OAUTH_REFRESH_TOKEN"),
		},
	}, site)
}

// number reads a whole number from the environment.
func number(name string, standard, low, high int) (int, error) {
	text := os.Getenv(name)
	if text == "" {
		return standard, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < low || n > high {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, low, high)
	}
	return n, nil
}

// files reads where files on pages go, and how large they can be.
func files(db *pgxpool.Pool) (*attachments.Service, error) {
	size, err := number("SOPHIDORA_FILE_MB", 100, 0, 1024)
	if err != nil {
		return nil, err
	}
	keep, err := number("SOPHIDORA_S3_KEEP_DAYS", 7, 1, 3650)
	if err != nil {
		return nil, err
	}
	bucket, err := s3.New(s3.Config{
		URL: os.Getenv("SOPHIDORA_S3_URL"), Region: os.Getenv("SOPHIDORA_S3_REGION"),
		AccessKey: os.Getenv("SOPHIDORA_S3_ACCESS_KEY"), SecretKey: os.Getenv("SOPHIDORA_S3_SECRET_KEY"),
	})
	if err != nil {
		return nil, err
	}
	return &attachments.Service{DB: db, Limit: int64(size) << 20, Bucket: bucket, KeepDays: keep}, nil
}

// imports reads where exports are, and how large an uploaded one can be.
func imports() (confluence.Service, error) {
	size, err := number("SOPHIDORA_IMPORT_MB", 2048, 0, 1<<20)
	if err != nil {
		return confluence.Service{}, err
	}
	folder := confluence.Folder(os.Getenv("SOPHIDORA_IMPORT_DIR"))
	return confluence.Service{Folder: folder, UploadLimit: int64(size) << 20}, folder.Check()
}

// run serves until ctx is cancelled, then lets open requests finish. It calls
// ready with the site's address once requests are accepted.
func run(ctx context.Context, ready func(address string)) error {
	site, err := siteURL()
	if err != nil {
		return err
	}
	if unencrypted(site) {
		slog.Warn("SOPHIDORA_URL has no HTTPS, so others on the way can read passwords")
	}
	post, err := sender(site)
	if err != nil {
		return err
	}
	oidc, err := provider()
	if err != nil {
		return err
	}
	gidoraCfg, err := gidoraConfig()
	if err != nil {
		return err
	}
	networks, err := proxies()
	if err != nil {
		return err
	}
	stored, err := files(nil)
	if err != nil {
		return err
	}
	exports, err := imports()
	if err != nil {
		return err
	}
	addr := os.Getenv("SOPHIDORA_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer func() { _ = ln.Close() }()
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	stored.DB = db
	if err := stored.Check(ctx); err != nil {
		return err
	}
	handler, err := server.New(server.Config{App: web.Dist(), DB: db, Files: stored, URL: site, Email: post != nil, Imports: exports, OIDC: oidc, Gidora: gidoraCfg, Proxies: networks})
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	address := "http://" + ln.Addr().String()
	slog.Info("sophidora is ready", "address", address, "version", version)
	ready(address)

	background, stop := context.WithCancel(ctx)
	var work sync.WaitGroup
	work.Go(func() { stored.Run(background) })
	work.Go(func() { (&search.Service{DB: db}).Run(background) })
	exports.DB = db
	work.Go(func() { exports.Run(background) })
	work.Go(func() { notifications.Emails{DB: db, Mail: post, Site: site}.Run(background) })
	defer work.Wait()
	defer stop()

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// parse refuses words that no flag takes, such as a password by mistake.
func parse(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("%s takes only the options that `sophidora help` shows", flags.Name())
	}
	return nil
}

// addUser adds an account. Until there are pages for it, this is also how the
// first administrator is made.
func addUser(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	var u auth.User
	flags := flag.NewFlagSet("add-user", flag.ContinueOnError)
	flags.StringVar(&u.Email, "email", "", "email address, used to sign in")
	flags.StringVar(&u.Name, "name", "", "name that other people see")
	flags.BoolVar(&u.Administrator, "admin", false, "may see and change everything")
	none := flags.Bool("no-password", false, "only for single sign-on")
	if err := parse(flags, args); err != nil {
		return err
	}
	password := ""
	if !*none {
		var err error
		if password, err = readPassword(in, out); err != nil {
			return fmt.Errorf("read the password: %w", err)
		}
		if password == "" {
			return errors.New("the password is empty: use -no-password for someone who only uses single sign-on")
		}
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	id, err := auth.AddUser(ctx, db, u, password)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Added %s with ID %s\n", u.Email, id)
	return err
}

func setPassword(ctx context.Context, args []string, in *os.File, out io.Writer) error {
	flags := flag.NewFlagSet("set-password", flag.ContinueOnError)
	email := flags.String("email", "", "email address of the account")
	revoke := flags.Bool("revoke-tokens", false, "also end the API tokens of the account")
	if err := parse(flags, args); err != nil {
		return err
	}
	password, err := readPassword(in, out)
	if err != nil {
		return fmt.Errorf("read the password: %w", err)
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	tokens, err := auth.SetPassword(ctx, db, *email, password, *revoke)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "The password was changed.")
	if tokens > 0 {
		_, err = fmt.Fprintf(out, "%d API tokens of this account still work. If someone else knew the password, end them with -revoke-tokens.\n", tokens)
	}
	return err
}

func setActive(ctx context.Context, command string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	email := flags.String("email", "", "email address of the account")
	if err := parse(flags, args); err != nil {
		return err
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	active, done := command == "activate-user", "They can't sign in any more, and their sessions and API tokens have ended."
	if active {
		done = "They can sign in again. They need new API tokens."
	}
	if err := auth.SetActive(ctx, db, *email, active); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, done)
	return err
}

func testEmail(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("test-email", flag.ContinueOnError)
	to := flags.String("to", "", "address to send to")
	if err := parse(flags, args); err != nil {
		return err
	}
	if a, err := netmail.ParseAddress(*to); err != nil || a.Address != *to {
		return errors.New("-to must be an email address")
	}
	site, err := siteURL()
	if err != nil {
		return err
	}
	s, err := sender(site)
	if err != nil {
		return err
	}
	if s == nil {
		return errors.New("set SOPHIDORA_SMTP_ADDR and SOPHIDORA_SMTP_FROM to send email")
	}
	if err := s.Send(ctx, mail.Message{To: *to, Text: mail.Phrase{Key: "email.test"}, Link: site, Button: mail.Phrase{Key: "email.open"}}); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "The mail server took the message.")
	return err
}

func checkExport(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("check-export", flag.ContinueOnError)
	file := flags.String("file", "", "the zip file that Confluence made")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *file == "" {
		return errors.New("-file must name the zip file that Confluence made")
	}
	export, err := confluence.Open(*file)
	if err != nil {
		return err
	}
	defer func() { _ = export.Close() }()
	if err := export.Report(out); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "\nThis only read the file. Nothing was imported.")
	return err
}

func importExport(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("import", flag.ContinueOnError)
	file := flags.String("file", "", "the zip file that Confluence made")
	owner := flags.String("owner", "", "email address of the account that gets the spaces")
	versions := flags.Int("versions", 0, "how many versions of each page to bring, 0 for all")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *file == "" || *owner == "" {
		return errors.New("-file must name the zip file that Confluence made, and -owner the email address of the account that gets the spaces")
	}
	if *versions < 0 {
		return errors.New("-versions must be a number from 1, or 0 for all")
	}
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	id, err := auth.ActiveAccount(ctx, db, *owner)
	if err != nil {
		return err
	}
	export, err := confluence.Open(*file)
	if err != nil {
		return err
	}
	defer func() { _ = export.Close() }()
	if err := export.Report(out); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "\nImport"); err != nil {
		return err
	}
	if err := export.Import(ctx, db, confluence.ImportOptions{Owner: id, Versions: *versions}, out); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "\nNext: an administrator can say on the page \"Imported people\" who is who, and fill the new groups.\nUntil then, these people and groups have no access.")
	return err
}

// readPassword asks at a terminal without showing the password. Otherwise it
// reads one line.
func readPassword(in *os.File, out io.Writer) (string, error) {
	return readSecret(in, out, "Password (at least 12 characters): ")
}

func readSecret(in *os.File, out io.Writer, prompt string) (string, error) {
	if fd := int(in.Fd()); term.IsTerminal(fd) {
		_, _ = fmt.Fprint(out, prompt)
		password, err := term.ReadPassword(fd)
		_, _ = fmt.Fprintln(out)
		return string(password), err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}

package confluence

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/sophidora/internal/attachments"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const (
	pause = 2 * time.Second
	// A run whose server said nothing for so long has ended with it.
	silence = "interval '1 minute'"
	// maxReport is in bytes. The end of a longer report is left out.
	maxReport = 1 << 20
)

var (
	errOff     = httpapi.Fail(http.StatusForbidden, "Importing on the site is turned off. Set SOPHIDORA_IMPORT_DIR on the server.")
	errFile    = httpapi.Fail(http.StatusNotFound, "There is no such file.")
	errRunning = httpapi.Fail(http.StatusConflict, "Another check or import isn't finished yet.")
)

type run struct {
	ID        string     `json:"id"`
	File      string     `json:"file"`
	Importing bool       `json:"importing"`
	State     string     `json:"state"`
	Stopping  bool       `json:"stopping"`
	Done      int        `json:"pagesDone"`
	Pages     int        `json:"pages"`
	Report    string     `json:"report"`
	Created   time.Time  `json:"createdAt"`
	Finished  *time.Time `json:"finishedAt"`
}

// imports says what can be imported, and how the last run goes.
func (s *Service) imports(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	files, err := s.Folder.files()
	if err != nil {
		return err
	}
	if err := s.bury(r.Context()); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, file, importing, state, stopping, pages_done, pages, report, created_at, finished_at FROM import_runs ORDER BY id DESC LIMIT 1")
	if err != nil {
		return err
	}
	var last *run
	one, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[run])
	if err == nil {
		last = &one
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"enabled": s.Folder != "", "uploadLimit": s.UploadLimit, "files": files, "run": last})
	return nil
}

// bury ends runs whose server is gone.
func (s *Service) bury(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `UPDATE import_runs SET state = 'stopped', finished_at = now(), report = report || E'\nThe server stopped before this was finished.\n'
		WHERE state = 'running' AND alive_at < now() - `+silence)
	return err
}

func (s *Service) addExport(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	if s.Folder == "" {
		return errOff
	}
	if s.UploadLimit <= 0 {
		return httpapi.Fail(http.StatusForbidden, "Uploading exports is turned off on this server.")
	}
	form, err := r.MultipartReader()
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "Send the file as multipart/form-data.")
	}
	part, err := form.NextPart()
	for err == nil && part.FormName() != "file" {
		part, err = form.NextPart()
	}
	if err != nil {
		return httpapi.Invalid(map[string]string{"file": "Send one file, with its name."})
	}
	name := attachments.CleanName(part.FileName())
	if !usable(name) || len(name) > 200 {
		return httpapi.Invalid(map[string]string{"file": "It must be the zip file that Confluence made, with a name of up to 200 bytes."})
	}
	name, err = s.Folder.save(name, part, s.UploadLimit)
	switch {
	case errors.Is(err, errTooLarge):
		return httpapi.Fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("The file is larger than %d MiB. Put it into the folder on the server.", s.UploadLimit>>20))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return httpapi.Fail(http.StatusBadRequest, "The form with the file is not complete.")
	case err != nil:
		return err
	}
	httpapi.JSON(w, http.StatusCreated, map[string]string{"name": name})
	return nil
}

func (s *Service) deleteExport(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	path, err := s.Folder.path(r.PathValue("name"))
	if errors.Is(err, errNoFile) {
		return errFile
	}
	if err != nil {
		return err
	}
	var used bool
	if err := s.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM import_runs WHERE state IN ('waiting', 'running') AND file = $1)", r.PathValue("name")).Scan(&used); err != nil {
		return err
	}
	if used {
		return errRunning
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) start(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		File      string  `json:"file"`
		Importing bool    `json:"importing"`
		OwnerID   *string `json:"ownerId"`
		Versions  int     `json:"versions"`
	}](w, r)
	if err != nil {
		return err
	}
	if s.Folder == "" {
		return errOff
	}
	if _, err := s.Folder.path(body.File); errors.Is(err, errNoFile) {
		return errFile
	} else if err != nil {
		return err
	}
	if body.Versions < 0 || body.Versions > 1_000_000 {
		return httpapi.Invalid(map[string]string{"versions": "It must be a number from 1, or 0 for all."})
	}
	owner := u.ID
	if body.OwnerID != nil {
		err := s.DB.QueryRow(r.Context(), "SELECT id::text FROM users WHERE replace(id::text, '-', '') = replace($1, '-', '') AND active", *body.OwnerID).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Invalid(map[string]string{"ownerId": "There is no such account."})
		}
		if err != nil {
			return err
		}
	}
	if err := s.bury(r.Context()); err != nil {
		return err
	}
	_, err = s.DB.Exec(r.Context(), "INSERT INTO import_runs (file, importing, owner_id, versions, starter_id) VALUES ($1, $2, $3, $4, $5)", body.File, body.Importing, owner, body.Versions, u.ID)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "import_runs_one" {
		return errRunning
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) stop(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	_, err := s.DB.Exec(r.Context(), `UPDATE import_runs SET stopping = true, state = CASE state WHEN 'waiting' THEN 'stopped' ELSE state END,
		finished_at = CASE state WHEN 'waiting' THEN now() END WHERE state IN ('waiting', 'running')`)
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Run does what administrators start, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if s.Folder == "" {
		return
	}
	s.Folder.clean()
	for {
		if err := s.Next(ctx); err != nil && ctx.Err() == nil {
			slog.Error("run an import", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// Next does the run that waits, if this server has its file.
func (s *Service) Next(ctx context.Context) error {
	var id int64
	var name, owner string
	var importing bool
	var versions int
	err := s.DB.QueryRow(ctx, "SELECT id, file, importing, coalesce(owner_id::text, ''), versions FROM import_runs WHERE state = 'waiting'").Scan(&id, &name, &importing, &owner, &versions)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	path, err := s.Folder.path(name)
	if err != nil {
		return nil // another server can have it
	}
	tag, err := s.DB.Exec(ctx, "UPDATE import_runs SET state = 'running', alive_at = now() WHERE id = $1 AND state = 'waiting'", id)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	working, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &progress{}
	done := make(chan struct{})
	var beat sync.WaitGroup
	beat.Go(func() {
		ticker := time.NewTicker(pause)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if s.tell(ctx, id, p) {
					cancel()
				}
			}
		}
	})
	err = s.work(working, path, importing, ImportOptions{Owner: owner, Versions: versions, Progress: p.set}, p)
	close(done)
	beat.Wait()
	state := "done"
	switch {
	case working.Err() != nil && err != nil:
		state = "stopped"
		_, _ = io.WriteString(p, "\nIt was stopped. Spaces that aren't named above were not imported.\n")
	case err != nil:
		state = "failed"
		_, _ = fmt.Fprintf(p, "\n%s\n", err)
	}
	// Also when the server stops.
	last, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer stop()
	report, at, of := p.get()
	_, err = s.DB.Exec(last, "UPDATE import_runs SET state = $2, report = $3, pages_done = $4, pages = $5, finished_at = now() WHERE id = $1 AND state = 'running'", id, state, report, at, of)
	return err
}

// tell writes down how far a run is, and answers whether it should stop.
func (s *Service) tell(ctx context.Context, id int64, p *progress) (stop bool) {
	report, at, of := p.get()
	err := s.DB.QueryRow(ctx, "UPDATE import_runs SET alive_at = now(), report = $2, pages_done = $3, pages = $4 WHERE id = $1 AND state = 'running' RETURNING stopping", id, report, at, of).Scan(&stop)
	// Someone else ended it if it isn't running any more.
	return stop || errors.Is(err, pgx.ErrNoRows)
}

// work never lets a broken file end the whole server.
func (s *Service) work(ctx context.Context, path string, importing bool, o ImportOptions, w io.Writer) (err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("an import failed", "panic", r)
			err = errors.New("something in this file made the import fail")
		}
	}()
	if importing && o.Owner == "" {
		return errors.New("the account that should get the spaces is gone")
	}
	e, err := Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = e.Close() }()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := e.Report(w); err != nil || !importing {
		return err
	}
	if _, err := io.WriteString(w, "\nImport\n"); err != nil {
		return err
	}
	return e.Import(ctx, s.DB, o, w)
}

// progress keeps what a run says until it is written down.
type progress struct {
	mu     sync.Mutex
	report []byte
	at, of int
}

func (p *progress) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.report = append(p.report, data...)
	return len(data), nil
}

func (p *progress) set(at, of int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.at, p.of = at, of
}

func (p *progress) get() (report string, at, of int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data := p.report
	if len(data) > maxReport {
		data = data[:maxReport]
		for !utf8.RuneStart(p.report[len(data)]) {
			data = data[:len(data)-1]
		}
	}
	// What it quotes from a file can have what a text in the database can't.
	return strings.ReplaceAll(strings.ToValidUTF8(string(data), "\ufffd"), "\x00", ""), p.at, p.of
}

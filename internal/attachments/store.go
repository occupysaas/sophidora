package attachments

// Adapted from Gidora, https://github.com/occupysaas/gidora, commit
// 8fbdf5e2f5da44d9308af10e8fd3e19bff8441af.

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/sophidora/internal/s3"
)

// pieceSize is part of the stored format: a file's pieces are found by it.
const pieceSize = 512 << 10

// ErrTooLarge says that a file has more than the limit, and ErrBroken that it
// ended too early.
var (
	ErrTooLarge = errors.New("the file is too large")
	ErrBroken   = errors.New("the upload stopped")
)

// querier is the pool or a transaction.
type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Save stores a file of at most limit bytes. Nothing uses it until Use is called.
// If the result isn't needed, or after an error with an id, call Discard.
func Save(ctx context.Context, db querier, src io.Reader, declared string, limit int64) (id int64, err error) {
	if err := db.QueryRow(ctx, "INSERT INTO stored_files DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
		return 0, err
	}
	var piece bytes.Buffer
	var size int64
	var kind string
	for number := 0; ; number++ {
		piece.Reset()
		n, err := piece.ReadFrom(io.LimitReader(src, min(pieceSize, limit-size+1)))
		if err != nil {
			return id, errors.Join(ErrBroken, err)
		}
		if size += n; size > limit {
			return id, ErrTooLarge
		}
		if number == 0 {
			kind = typeOf(piece.Bytes(), declared)
		}
		if n > 0 {
			if _, err := db.Exec(ctx, "INSERT INTO stored_pieces (file_id, number, data) VALUES ($1, $2, $3)", id, number, piece.Bytes()); err != nil {
				return id, err
			}
		}
		if n < pieceSize {
			_, err := db.Exec(ctx, "UPDATE stored_files SET size = $2, media_type = $3 WHERE id = $1", id, size, kind)
			return id, err
		}
	}
}

// Use keeps a file that a version now has.
func Use(ctx context.Context, db querier, id int64) error {
	_, err := db.Exec(ctx, "UPDATE stored_files SET unused_since = NULL WHERE id = $1", id)
	return err
}

// Discard deletes a file that was never used, also when the sender has gone.
func Discard(ctx context.Context, db querier, id int64) error {
	_, err := db.Exec(context.WithoutCancel(ctx), "DELETE FROM stored_files WHERE id = $1 AND unused_since IS NOT NULL AND object_key IS NULL", id)
	return err
}

// images are the types that browsers may show here. They can't hold scripts.
var images = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// typeOf believes the content about being an image that browsers may show, and
// otherwise the sender.
func typeOf(start []byte, declared string) string {
	found, _, _ := strings.Cut(http.DetectContentType(start), ";")
	kind, _, err := mime.ParseMediaType(declared)
	if slices.Contains(images, found) || err != nil || !strings.Contains(kind, "/") || kind == "application/octet-stream" {
		return found
	}
	if slices.Contains(images, kind) || len(kind) > 100 || !utf8.ValidString(kind) {
		return "application/octet-stream"
	}
	return kind
}

// CleanName keeps the last part of a path, without characters that can't be seen
// and mislead. The result has at most 255 characters and keeps its extension.
func CleanName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) {
			return -1
		}
		return c
	}, strings.ToValidUTF8(name, "")))
	if name == "" {
		return "file"
	}
	if all := []rune(name); len(all) > 255 {
		end := []rune{}
		if dot := strings.LastIndex(name, "."); dot > 0 {
			if e := []rune(name[dot:]); len(e) <= 20 {
				end = e
			}
		}
		return string(all[:255-len(end)]) + string(end)
	}
	return name
}

// file reads a stored file piece by piece, from the database or the bucket.
type file struct {
	ctx      context.Context
	db       querier
	bucket   *s3.Client
	id, size int64
	at       int64
	piece    []byte
	held     int64 // the number of piece, or -1
}

func (s *Service) open(ctx context.Context, id, size int64) *file {
	return &file{ctx: ctx, db: s.DB, bucket: s.Bucket, id: id, size: size, held: -1}
}

func (f *file) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += f.at
	case io.SeekEnd:
		offset += f.size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start of the file")
	}
	f.at = offset
	return offset, nil
}

func (f *file) Read(p []byte) (int, error) {
	if f.at >= f.size {
		return 0, io.EOF
	}
	if number := f.at / pieceSize; number != f.held {
		if err := f.load(number); err != nil {
			return 0, err
		}
		f.held = number
	}
	start := f.at % pieceSize
	if start >= int64(len(f.piece)) {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, f.piece[start:])
	f.at += int64(n)
	return n, nil
}

func (f *file) load(number int64) error {
	// In one query, because the file can move while it is read.
	var key *string
	err := f.db.QueryRow(f.ctx, `SELECT p.data, CASE WHEN s.in_bucket THEN s.object_key END FROM stored_files s
		LEFT JOIN stored_pieces p ON p.file_id = s.id AND p.number = $2 WHERE s.id = $1`, f.id, number).Scan(&f.piece, &key)
	if err != nil || key == nil {
		return err
	}
	if f.bucket == nil {
		return errors.New("the file is in a bucket, but none is set up")
	}
	start := number * pieceSize
	end := min(start+pieceSize, f.size) - 1
	body, err := f.bucket.Read(f.ctx, *key, fmt.Sprintf("bytes=%d-%d", start, end))
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	f.piece, err = io.ReadAll(io.LimitReader(body, end-start+1))
	if err == nil && int64(len(f.piece)) != end-start+1 {
		err = io.ErrUnexpectedEOF
	}
	return err
}

const (
	movePause  = 5 * time.Second
	moveRetry  = 30 * time.Second
	sweepPause = time.Hour
)

// Check returns an error if files are in a bucket and none is set up. Nobody could
// open them.
func (s *Service) Check(ctx context.Context) error {
	if s.Bucket != nil {
		return nil
	}
	var there bool
	if err := s.DB.QueryRow(ctx, "SELECT EXISTS (SELECT FROM stored_files WHERE in_bucket)").Scan(&there); err != nil {
		return err
	}
	if there {
		return errors.New("files are in a bucket: set SOPHIDORA_S3_URL and the other settings for it")
	}
	return nil
}

// Run deletes what nothing uses and, with a bucket, moves files there, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	var all sync.WaitGroup
	all.Go(func() { keepLooking(ctx, sweepPause, sweepPause, "unused files were not deleted", s.Sweep) })
	if s.Bucket != nil {
		all.Go(func() { keepLooking(ctx, movePause, moveRetry, "files were not moved to the bucket", s.Move) })
	}
	all.Wait()
}

// keepLooking calls work at once and then every pause until ctx ends. After an
// error it waits longer.
func keepLooking(ctx context.Context, pause, afterError time.Duration, what string, work func(context.Context) error) {
	for {
		wait := pause
		if err := work(ctx); err != nil && ctx.Err() == nil {
			slog.Error(what, "error", err)
			wait = afterError
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Move moves the files that are in use to the bucket, oldest first. If several
// servers move the same one, they write the same object.
func (s *Service) Move(ctx context.Context) error {
	for {
		var id, size int64
		var kind, key string
		err := s.DB.QueryRow(ctx, `UPDATE stored_files SET object_key = coalesce(object_key, $1)
			WHERE id = (SELECT id FROM stored_files WHERE NOT in_bucket AND unused_since IS NULL ORDER BY id LIMIT 1)
			RETURNING id, size, media_type, object_key`, rand.Text()).Scan(&id, &size, &kind, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.Bucket.Store(ctx, key, kind, size, s.open(ctx, id, size)); err != nil {
			return fmt.Errorf("file %d: %w", id, err)
		}
		if got, found, err := s.Bucket.Size(ctx, key); err != nil {
			return err
		} else if !found || got != size {
			return fmt.Errorf("file %d did not arrive with its %d bytes", id, size)
		}
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			done, err := tx.Exec(ctx, "UPDATE stored_files SET in_bucket = true WHERE id = $1 AND NOT in_bucket", id)
			if err != nil || done.RowsAffected() == 0 {
				return err
			}
			_, err = tx.Exec(ctx, "DELETE FROM stored_pieces WHERE file_id = $1", id)
			return err
		})
		if err != nil {
			return err
		}
	}
}

// Sweep deletes the files that nothing has used for KeepDays. A copy of the
// database that isn't older still finds its files in the bucket.
func (s *Service) Sweep(ctx context.Context) error {
	const used = "EXISTS (SELECT FROM attachment_versions v WHERE v.file_id = f.id)"
	if _, err := s.DB.Exec(ctx, "UPDATE stored_files f SET unused_since = CASE WHEN "+used+" THEN NULL ELSE now() END WHERE (unused_since IS NULL) <> "+used); err != nil {
		return err
	}
	for {
		done := true
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			// The row goes first: the database refuses if a version has it by now.
			var key *string
			err := tx.QueryRow(ctx, `DELETE FROM stored_files WHERE id = (SELECT id FROM stored_files f WHERE unused_since < now() - make_interval(days => $1)
				AND NOT `+used+` ORDER BY unused_since LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING object_key`, s.keep()).Scan(&key)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			done = false
			if key == nil {
				return nil
			}
			if s.Bucket == nil {
				return errors.New("an unused file is in a bucket, but none is set up")
			}
			return s.Bucket.Delete(ctx, *key)
		})
		if err != nil || done {
			return err
		}
	}
}

func (s *Service) keep() int {
	if s.KeepDays <= 0 {
		return 7
	}
	return s.KeepDays
}

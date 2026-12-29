package attachments

import (
	"bytes"
	"errors"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/s3"
	"github.com/occupysaas/sophidora/internal/s3/s3test"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

// withPage has a page of someone, and a bucket that nothing moved to yet.
func withPage(t *testing.T) (s *Service, bucket *s3test.Server, page int64, person string) {
	t.Helper()
	bucket = s3test.New(t)
	client, err := s3.New(s3.Config{URL: bucket.URL, Region: s3test.Region, AccessKey: s3test.AccessKey, SecretKey: s3test.SecretKey})
	if err != nil {
		t.Fatal(err)
	}
	s = &Service{DB: storetest.New(t), Bucket: client}
	if err := s.DB.QueryRow(t.Context(), "INSERT INTO users (email, name) VALUES ('a@example.com', 'A') RETURNING id").Scan(&person); err != nil {
		t.Fatal(err)
	}
	err = s.DB.QueryRow(t.Context(), `WITH s AS (INSERT INTO spaces (key, name, author_id, owner_id) VALUES ('K', 'K', $1, $1) RETURNING id)
		INSERT INTO pages (space_id, title, place, author_id, owner_id) SELECT id, 'P', 1, $1, $1 FROM s RETURNING id`, person).Scan(&page)
	if err != nil {
		t.Fatal(err)
	}
	return s, bucket, page, person
}

func (s *Service) keepFile(t *testing.T, page int64, person, name string, data []byte) int64 {
	t.Helper()
	id, err := Save(t.Context(), s.DB, bytes.NewReader(data), "", 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(t.Context(), s.DB, func(tx pgx.Tx) error {
		_, err := Add(t.Context(), tx, page, name, id, person, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s *Service) count(t *testing.T, sql string) (n int) {
	t.Helper()
	if err := s.DB.QueryRow(t.Context(), "SELECT count(*) FROM "+sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReadStored(t *testing.T) {
	t.Parallel()
	s, bucket, page, person := withPage(t)
	for _, size := range []int{0, 1, pieceSize - 1, pieceSize, pieceSize + 1, 2*pieceSize + 7} {
		data := bytes.Repeat([]byte("0123456789abcde"), size/15+1)[:size]
		id := s.keepFile(t, page, person, "a", data)
		for _, where := range []string{"the database", "the bucket"} {
			if err := iotest.TestReader(s.open(t.Context(), id, int64(size)), data); err != nil {
				t.Errorf("%d bytes from %s: %v", size, where, err)
			}
			if err := s.Move(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.Check(t.Context()); err != nil {
		t.Error(err)
	}
	if err := (&Service{DB: s.DB}).Check(t.Context()); err == nil {
		t.Error("it would start without the bucket")
	}
	if left := s.count(t, "stored_pieces"); left != 0 || len(bucket.Objects()) != 6 {
		t.Errorf("%d pieces are left, and %d objects there", left, len(bucket.Objects()))
	}
}

func TestReadWhileItMoves(t *testing.T) {
	t.Parallel()
	s, _, page, person := withPage(t)
	data := bytes.Repeat([]byte("x"), 3*pieceSize)
	f := s.open(t.Context(), s.keepFile(t, page, person, "a", data), int64(len(data)))
	start := make([]byte, 10)
	if _, err := io.ReadFull(f, start); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(t.Context()); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(f)
	if err != nil || len(rest) != len(data)-10 {
		t.Errorf("%d bytes, %v", len(rest), err)
	}
}

func TestMoveAfterAnError(t *testing.T) {
	t.Parallel()
	s, bucket, page, person := withPage(t)
	s.keepFile(t, page, person, "a", []byte("text"))
	bucket.Fail("403", "403", "403", "403", "403")
	if err := s.Move(t.Context()); err == nil {
		t.Fatal("it moved")
	}
	if s.count(t, "stored_pieces") != 1 {
		t.Fatal("the file is gone")
	}
	bucket.Fail()
	if err := s.Move(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := bucket.Objects(); len(got) != 1 || string(got[0].Data) != "text" {
		t.Errorf("objects = %v", got)
	}
}

func TestSweep(t *testing.T) {
	t.Parallel()
	s, bucket, page, person := withPage(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := s.DB.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func(files, objects int) {
		t.Helper()
		if err := s.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := s.count(t, "stored_files"); got != files || len(bucket.Objects()) != objects {
			t.Errorf("%d files and %d objects, want %d and %d", got, len(bucket.Objects()), files, objects)
		}
	}
	s.keepFile(t, page, person, "stays", []byte("a"))
	s.keepFile(t, page, person, "goes", []byte("b"))
	if err := s.Move(t.Context()); err != nil {
		t.Fatal(err)
	}
	// An upload that stopped.
	if _, err := Save(t.Context(), s.DB, iotest.ErrReader(errors.New("gone")), "", 10); !errors.Is(err, ErrBroken) {
		t.Fatal(err)
	}
	sweep(3, 2)
	exec("DELETE FROM attachments WHERE title = 'goes'")
	sweep(3, 2) // not before the time is over
	exec("UPDATE stored_files SET unused_since = unused_since - interval '8 days'")
	bucket.Fail("403", "403", "403", "403", "403")
	if err := s.Sweep(t.Context()); err == nil {
		t.Error("an object stayed without an error")
	}
	bucket.Fail()
	sweep(1, 1)
}

func TestTypeOf(t *testing.T) {
	t.Parallel()
	for _, tt := range [][3]string{
		{"\x89PNG\r\n\x1a\n", "text/html", "image/png"}, {"<html>", "image/png", "application/octet-stream"}, {"<html>", "", "text/html"},
		{"%PDF-1.7", "application/octet-stream", "application/pdf"}, {"a,b", "text/csv; charset=utf-8", "text/csv"}, {"a", "nonsense", "text/plain"},
	} {
		if got := typeOf([]byte(tt[0]), tt[1]); got != tt[2] {
			t.Errorf("typeOf(%q, %q) = %q, want %q", tt[0], tt[1], got, tt[2])
		}
	}
}

func TestCleanName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"a.txt": "a.txt", "../../etc/passwd": "passwd", `C:\a b.txt`: "a b.txt", "a\x00\n\u202etxt.exe": "atxt.exe", " ": "file", "": "file", "a/": "file",
		strings.Repeat("ü", 300) + ".docx": strings.Repeat("ü", 250) + ".docx",
	} {
		if got := CleanName(name); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", name, got, want)
		}
	}
}

func FuzzPreview(f *testing.F) {
	for _, write := range []func(io.Writer) error{
		func(w io.Writer) error { return png.Encode(w, corner(9, 7)) },
		func(w io.Writer) error { return jpeg.Encode(w, corner(9, 7), nil) },
		func(w io.Writer) error { return gif.Encode(w, corner(9, 7), nil) },
	} {
		var out bytes.Buffer
		if err := write(&out); err != nil {
			f.Fatal(err)
		}
		f.Add(out.Bytes())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, small, large, err := makePreview(t.Context(), bytes.NewReader(data)); err == nil && (len(small) == 0 || len(large) == 0) || err != nil && !errors.Is(err, errNoPreview) {
			t.Fatalf("got %d and %d bytes, %v", len(small), len(large), err)
		}
	})
}

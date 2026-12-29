package server

import (
	"io"
	"net/http"
	"time"
)

// grace is how long a request's body may take, besides a second for each
// kilobyte that has arrived.
const grace = 30 * time.Second

// answer is how long working on a request and sending the answer may take.
const answer = 5 * time.Minute

// inTime ends requests that come in or are taken off too slowly. Otherwise a few
// computers could keep every connection busy with almost no data.
func inTime(next http.Handler, grace time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn := http.NewResponseController(w)
		_ = conn.SetWriteDeadline(time.Now().Add(answer))
		if r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		body := &slowBody{ReadCloser: r.Body, conn: conn, until: time.Now().Add(grace)}
		r.Body = body
		next.ServeHTTP(w, r)
		if !body.ended {
			// The server reads some of the rest, to use the connection again.
			_ = conn.SetReadDeadline(time.Now().Add(min(grace, 5*time.Second)))
		}
	})
}

type slowBody struct {
	io.ReadCloser
	conn  *http.ResponseController
	until time.Time
	bytes time.Duration
	ended bool
}

// end is when the next part must have arrived. Dividing first keeps the number
// small enough for files of many gigabytes.
func (b *slowBody) end() time.Time {
	return b.until.Add(b.bytes * (time.Second / 1024))
}

func (b *slowBody) Read(p []byte) (int, error) {
	until := b.end()
	_ = b.conn.SetReadDeadline(until)
	_ = b.conn.SetWriteDeadline(until.Add(answer))
	n, err := b.ReadCloser.Read(p)
	b.bytes += time.Duration(n)
	if err == io.EOF {
		// From here the server waits on the connection to see whether the sender goes.
		b.ended = true
		_ = b.conn.SetReadDeadline(time.Time{})
		_ = b.conn.SetWriteDeadline(time.Now().Add(answer))
	}
	return n, err
}

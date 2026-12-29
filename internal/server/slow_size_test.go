package server

import (
	"testing"
	"time"
)

// A large export must not run out of time because the number got too big.
func TestTimeForLargeBodies(t *testing.T) {
	t.Parallel()
	start := time.Now()
	for _, size := range []time.Duration{1 << 10, 1 << 31, 1 << 40} {
		b := slowBody{until: start, bytes: size}
		if got, want := b.end().Sub(start).Seconds(), float64(size)/1024; got < want*0.99 || got > want*1.01 {
			t.Errorf("%d bytes get %.0f s, want %.0f", size, got, want)
		}
	}
}

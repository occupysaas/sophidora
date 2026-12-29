package attachments

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

// corner is a grey picture with a red corner at its start.
func corner(w, h int) *image.RGBA {
	p := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{90, 90, 90, 255}
			if x < w/4 && y < h/4 {
				c = color.RGBA{255, 0, 0, 255}
			}
			p.SetRGBA(x, y, c)
		}
	}
	return p
}

func encoded(t *testing.T, write func(io.Writer) error) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func asJPEG(t *testing.T, p image.Image) []byte {
	return encoded(t, func(w io.Writer) error { return jpeg.Encode(w, p, nil) })
}

func asPNG(t *testing.T, p image.Image) []byte {
	return encoded(t, func(w io.Writer) error { return png.Encode(w, p) })
}

// withExif adds a note of the rotation and some text to a JPEG.
func withExif(picture []byte, order binary.AppendByteOrder, mark string, turn uint16) []byte {
	part := order.AppendUint32(order.AppendUint16([]byte("Exif\x00\x00"+mark), 42), 8)
	part = order.AppendUint16(part, 1)
	part = order.AppendUint32(order.AppendUint16(order.AppendUint16(part, 0x0112), 3), 1)
	part = order.AppendUint16(order.AppendUint16(part, turn), 0)
	part = append(part, "SECRETPLACE"...)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(part)+2))...)
	return append(append(out, part...), picture[2:]...)
}

func previewed(t *testing.T, file []byte) (kind string, small, large image.Image) {
	t.Helper()
	kind, a, b, err := makePreview(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("SECRET")) || bytes.Contains(a, []byte("SECRET")) {
		t.Error("the preview has the original's metadata")
	}
	if small, _, err = image.Decode(bytes.NewReader(a)); err != nil {
		t.Fatal(err)
	}
	if large, _, err = image.Decode(bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	return kind, small, large
}

func TestPreviewSizes(t *testing.T) {
	clear := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	frames := &gif.GIF{}
	for range 50 {
		frames.Image = append(frames.Image, image.NewPaletted(image.Rect(0, 0, 300, 100), color.Palette{color.Black, color.White}))
		frames.Delay = append(frames.Delay, 1)
	}
	for name, c := range map[string]struct {
		file         []byte
		kind         string
		small, large image.Point
	}{
		"wide JPEG":   {asJPEG(t, corner(2048, 1024)), "image/jpeg", image.Pt(256, 128), image.Pt(1024, 512)},
		"high PNG":    {asPNG(t, corner(300, 3000)), "image/jpeg", image.Pt(25, 256), image.Pt(102, 1024)},
		"line":        {asPNG(t, corner(5000, 1)), "image/jpeg", image.Pt(256, 1), image.Pt(1024, 1)},
		"small":       {asPNG(t, corner(8, 8)), "image/jpeg", image.Pt(8, 8), image.Pt(8, 8)},
		"transparent": {asPNG(t, clear), "image/png", image.Pt(40, 30), image.Pt(40, 30)},
		"grey 16 bit": {asPNG(t, image.NewGray16(image.Rect(0, 0, 500, 500))), "image/jpeg", image.Pt(256, 256), image.Pt(500, 500)},
		"many frames": {encoded(t, func(w io.Writer) error { return gif.EncodeAll(w, frames) }), "image/jpeg", image.Pt(256, 85), image.Pt(300, 100)},
	} {
		t.Run(name, func(t *testing.T) {
			kind, small, large := previewed(t, c.file)
			if kind != c.kind || small.Bounds().Size() != c.small || large.Bounds().Size() != c.large {
				t.Errorf("got %s %v %v", kind, small.Bounds().Size(), large.Bounds().Size())
			}
		})
	}
}

// Where the red corner ends up for each value of the orientation.
func TestPreviewRotation(t *testing.T) {
	plain := asJPEG(t, corner(400, 200))
	for turn, want := range [][2]bool{
		1: {false, false}, 2: {true, false}, 3: {true, true}, 4: {false, true},
		5: {false, false}, 6: {true, false}, 7: {true, true}, 8: {false, true},
	} {
		if turn == 0 {
			continue
		}
		file := withExif(plain, binary.BigEndian, "MM", uint16(turn))
		if turn%2 == 0 {
			file = withExif(plain, binary.LittleEndian, "II", uint16(turn))
		}
		_, _, p := previewed(t, file)
		size := image.Pt(400, 200)
		if turn >= 5 {
			size = image.Pt(200, 400)
		}
		if p.Bounds().Size() != size {
			t.Errorf("%d: size %v", turn, p.Bounds().Size())
		}
		at := image.Pt(10, 10)
		if want[0] {
			at.X = size.X - 10
		}
		if want[1] {
			at.Y = size.Y - 10
		}
		if r, g, _, _ := p.At(at.X, at.Y).RGBA(); r < 0xd000 || g > 0x3000 {
			t.Errorf("%d: no red at %v", turn, at)
		}
	}
	for _, turn := range []uint16{0, 9, 65535} {
		if _, _, p := previewed(t, withExif(plain, binary.BigEndian, "MM", turn)); p.Bounds().Dx() != 400 {
			t.Errorf("%d turned the picture", turn)
		}
	}
}

func TestShrinkAverages(t *testing.T) {
	stripes := image.NewGray(image.Rect(0, 0, 300, 300))
	for n := range stripes.Pix {
		stripes.Pix[n] = uint8(n % 2 * 255)
	}
	for _, c := range shrink(stripes, 100, 100).Pix[:4*90] {
		if c < 80 {
			t.Fatalf("got %d, which isn't an average", c)
		}
	}
	white := image.NewUniform(color.White)
	full := image.NewRGBA(image.Rect(0, 0, 777, 333))
	for y := range 333 {
		for x := range 777 {
			full.Set(x, y, white.C)
		}
	}
	for _, c := range shrink(full, 256, 256).Pix {
		if c != 255 {
			t.Fatalf("white became %d", c)
		}
	}
}

func TestNoPreview(t *testing.T) {
	picture, photo := asPNG(t, corner(300, 300)), asJPEG(t, corner(300, 300))
	resized := func(w, h uint32) []byte {
		file := bytes.Clone(picture)
		binary.BigEndian.PutUint32(file[16:], w)
		binary.BigEndian.PutUint32(file[20:], h)
		binary.BigEndian.PutUint32(file[29:], crc32.ChecksumIEEE(file[12:29]))
		return file
	}
	// The size of a frame header counts, not how much data follows.
	at := bytes.Index(photo, []byte{0xff, 0xc0})
	largePhoto := bytes.Clone(photo)
	binary.BigEndian.PutUint16(largePhoto[at+5:], 65500)
	binary.BigEndian.PutUint16(largePhoto[at+7:], 65500)
	for name, file := range map[string][]byte{
		"large PNG": resized(60000, 60000), "large JPEG": largePhoto,
	} {
		// Refused by its size alone, before anything is decoded.
		if _, _, err := decode(&patient{ctx: t.Context(), src: bytes.NewReader(file)}); err != errNoPreview {
			t.Errorf("%s: %v", name, err)
		}
	}
	damaged := bytes.Clone(picture)
	damaged[40] ^= 0xff
	for name, file := range map[string][]byte{
		"empty": nil, "text": []byte("just some words that are long enough"),
		"svg":        []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"half PNG":   picture[:len(picture)/2],
		"half JPEG":  photo[:len(photo)/2],
		"only start": append([]byte{0xff, 0xd8, 0xff, 0xe1, 0xff, 0xff}, make([]byte, 40)...),
		"no width":   resized(0, 5), "largest": resized(1<<31-1, 1<<31-1), "damaged": damaged,
	} {
		if _, _, _, err := makePreview(t.Context(), bytes.NewReader(file)); !errors.Is(err, errNoPreview) {
			t.Errorf("%s: %v", name, err)
		}
	}

	late, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, _, err := makePreview(late, bytes.NewReader(picture)); !errors.Is(err, errNoPreview) {
		t.Errorf("too late: %v", err)
	}
	// A database that fails says nothing about the picture.
	lost := errors.New("connection lost")
	if _, _, _, err := makePreview(t.Context(), failing{bytes.NewReader(picture), lost}); !errors.Is(err, lost) {
		t.Errorf("a failed read became %v", err)
	}
}

type failing struct {
	io.ReadSeeker
	err error
}

func (f failing) Read([]byte) (int, error) { return 0, f.err }

func TestProgressiveCountsMore(t *testing.T) {
	photo := asJPEG(t, corner(16, 16))
	at := bytes.Index(photo, []byte{0xff, 0xc0})
	for _, c := range []struct {
		marker byte
		w, h   uint16
		large  bool
	}{{0xc0, 6000, 6000, false}, {0xc2, 6000, 6000, true}} {
		file := bytes.Clone(photo)
		file[at+1] = c.marker
		binary.BigEndian.PutUint16(file[at+5:], c.h)
		binary.BigEndian.PutUint16(file[at+7:], c.w)
		read := &patient{ctx: t.Context(), src: bytes.NewReader(file)}
		// The small one goes on to the data, which ends too early.
		if _, _, err := decode(read); err == nil || errors.Is(err, errNoPreview) != c.large {
			t.Errorf("%x: %v", c.marker, err)
		}
	}
}

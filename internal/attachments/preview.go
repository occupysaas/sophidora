package attachments

// Adapted from Gidora, https://github.com/occupysaas/gidora, commit
// 8fbdf5e2f5da44d9308af10e8fd3e19bff8441af.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
)

const (
	smallSide = 256
	largeSide = 1024
	// maxDecoded limits the memory that one picture takes, in bytes.
	maxDecoded = 200e6
)

// patient stops reading when ctx ends, and remembers why reading failed.
type patient struct {
	ctx context.Context
	src io.ReadSeeker
	err error
}

func (p *patient) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.src.Read(b)
	if err != nil && err != io.EOF {
		p.err = err
	}
	return n, err
}

func (p *patient) start() (*bufio.Reader, error) {
	if _, err := p.src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return bufio.NewReaderSize(p, 64<<10), nil
}

// makePreview returns two small copies of a picture and their type. The file
// can be anything: errNoPreview says that it is broken, too large, too slow or no
// picture. Every other error comes from src.
func makePreview(ctx context.Context, src io.ReadSeeker) (kind string, small, large []byte, err error) {
	p := &patient{ctx: ctx, src: src}
	picture, turn, err := decode(p)
	if err != nil {
		if p.err != nil && ctx.Err() == nil {
			return "", nil, nil, p.err
		}
		return "", nil, nil, errNoPreview
	}
	copied := rotate(shrink(picture, largeSide, largeSide), turn)
	kind = "image/png"
	if copied.Opaque() {
		kind = "image/jpeg"
	}
	if large, err = encode(copied, kind); err == nil {
		small, err = encode(shrink(copied, smallSide, smallSide), kind)
	}
	return kind, small, large, err
}

// decode reads the first frame. turn is the rotation that a camera noted.
func decode(p *patient) (picture image.Image, turn int, err error) {
	r, err := p.start()
	if err != nil {
		return nil, 0, err
	}
	head, err := r.Peek(29)
	if err != nil {
		return nil, 0, err
	}
	turn = 1
	var config func(io.Reader) (image.Config, error)
	var read func(io.Reader) (image.Image, error)
	// How often decoding holds the picture, and what it needs besides.
	copies, extra := int64(1), int64(0)
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		config, read = png.DecodeConfig, png.Decode
		if head[28] != 0 { // interlaced: each pass is a picture of its own
			copies = 2
		}
	case bytes.HasPrefix(head, []byte("GIF8")):
		config, read = gif.DecodeConfig, gif.Decode
	case bytes.HasPrefix(head, []byte{0xff, 0xd8}):
		config, read = jpeg.DecodeConfig, jpeg.Decode
		var progressive bool
		progressive, turn = readJPEG(r)
		if progressive { // keeps 4 bytes for each value until the last scan
			extra = 4
		}
	default:
		return nil, 0, errNoPreview
	}
	if r, err = p.start(); err != nil {
		return nil, 0, err
	}
	c, err := config(r)
	if err != nil {
		return nil, 0, err
	}
	pixels := int64(c.Width) * int64(c.Height)
	if c.Width <= 0 || c.Height <= 0 || pixels > maxDecoded || pixels*(bytesPerPixel(c.ColorModel)*copies+extra*channels(c.ColorModel)) > maxDecoded {
		return nil, 0, errNoPreview
	}
	if r, err = p.start(); err != nil {
		return nil, 0, err
	}
	if picture, err = read(r); err == nil && picture.Bounds().Empty() {
		err = errNoPreview // a GIF can have an empty frame
	}
	return picture, turn, err
}

func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.GrayModel:
		return 1
	case color.Gray16Model:
		return 2
	case color.RGBA64Model, color.NRGBA64Model, color.CMYKModel:
		return 8
	}
	if _, ok := m.(color.Palette); ok {
		return 1
	}
	return 4
}

func channels(m color.Model) int64 {
	switch m {
	case color.GrayModel:
		return 1
	case color.CMYKModel:
		return 4
	}
	return 3
}

// readJPEG looks through the parts before the picture. What it can't follow
// counts as progressive, which needs the most memory.
func readJPEG(r *bufio.Reader) (progressive bool, turn int) {
	turn = 1
	if _, err := r.Discard(2); err != nil {
		return true, turn
	}
	for {
		var head [4]byte
		if _, err := io.ReadFull(r, head[:]); err != nil || head[0] != 0xff {
			return true, turn
		}
		size := int(binary.BigEndian.Uint16(head[2:])) - 2
		switch marker := head[1]; {
		case marker == 0xc0 || marker == 0xc1:
			return false, turn
		case marker < 0xc0 || marker == 0xc2 || marker >= 0xd0 && marker <= 0xda || marker == 0xff || size < 0:
			return true, turn
		case marker == 0xe1:
			part := make([]byte, size)
			if _, err := io.ReadFull(r, part); err != nil {
				return true, turn
			}
			if found := orientation(part); found != 0 {
				turn = found
			}
		default:
			if _, err := r.Discard(size); err != nil {
				return true, turn
			}
		}
	}
}

// orientation finds the rotation in Exif data, from 1 to 8, or returns 0.
func orientation(part []byte) int {
	data, ok := bytes.CutPrefix(part, []byte("Exif\x00\x00"))
	if !ok || len(data) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if data[0] == 'I' {
		order = binary.LittleEndian
	}
	at := int64(order.Uint32(data[4:]))
	if at+2 > int64(len(data)) {
		return 0
	}
	count := int(order.Uint16(data[at:]))
	entries := data[at+2:]
	for ; count > 0 && len(entries) >= 12; count, entries = count-1, entries[12:] {
		if order.Uint16(entries) != 0x0112 {
			continue
		}
		if turn := int(order.Uint16(entries[8:])); turn <= 8 {
			return turn
		}
		return 0
	}
	return 0
}

// rotate turns a picture upright. turn is a value of the Exif orientation.
func rotate(src *image.RGBA, turn int) *image.RGBA {
	if turn <= 1 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if turn >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range size.Dy() {
		for x := range size.Dx() {
			from := [...][2]int{
				2: {w - 1 - x, y}, 3: {w - 1 - x, h - 1 - y}, 4: {x, h - 1 - y},
				5: {y, x}, 6: {y, h - 1 - x}, 7: {w - 1 - y, h - 1 - x}, 8: {w - 1 - y, x},
			}[turn]
			out.SetRGBA(x, y, src.RGBAAt(from[0], from[1]))
		}
	}
	return out
}

// fit returns the size that keeps the shape of w by h within a box.
func fit(w, h, boxW, boxH int) (int, int) {
	switch {
	case w <= boxW && h <= boxH:
		return w, h
	case int64(w)*int64(boxH) > int64(h)*int64(boxW):
		return boxW, max(1, int(int64(h)*int64(boxW)/int64(w)))
	default:
		return max(1, int(int64(w)*int64(boxH)/int64(h))), boxH
	}
}

// shrink copies a picture into a box. Each new pixel is the average of the area
// that it covers. It never enlarges.
func shrink(picture image.Image, boxW, boxH int) *image.RGBA {
	// All pictures of the standard library have this method.
	src := picture.(image.RGBA64Image)
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	outW, outH := fit(w, h, boxW, boxH)
	row := make([]uint64, 4*outW)
	sums := make([]uint64, 4*outW*outH)
	for y := range h {
		clear(row)
		for x := range w {
			c := src.RGBA64At(b.Min.X+x, b.Min.Y+y)
			at, first, second := share(x, w, outW)
			addPixel(row[4*at:], c, first)
			if second > 0 {
				addPixel(row[4*at+4:], c, second)
			}
		}
		at, first, second := share(y, h, outH)
		for n, v := range row {
			sums[4*outW*at+n] += v * first
			if second > 0 {
				sums[4*outW*(at+1)+n] += v * second
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	whole := uint64(w) * uint64(h) * 257 // from 16 to 8 bits
	for n, v := range sums {
		out.Pix[n] = uint8((v + whole/2) / whole)
	}
	return out
}

// share says onto which new pixel old pixel n falls, and with how much of it onto
// that one and the next. The shares of one new pixel add up to size.
func share(n, size, newSize int) (at int, first, second uint64) {
	start, end := int64(n)*int64(newSize), int64(n+1)*int64(newSize)
	at = int(start / int64(size))
	if border := int64(at+1) * int64(size); end > border {
		return at, uint64(border - start), uint64(end - border)
	}
	return at, uint64(newSize), 0
}

func addPixel(sum []uint64, c color.RGBA64, share uint64) {
	sum[0] += uint64(c.R) * share
	sum[1] += uint64(c.G) * share
	sum[2] += uint64(c.B) * share
	sum[3] += uint64(c.A) * share
}

func encode(picture *image.RGBA, kind string) ([]byte, error) {
	var out bytes.Buffer
	var err error
	if kind == "image/jpeg" {
		err = jpeg.Encode(&out, picture, &jpeg.Options{Quality: 88})
	} else {
		err = png.Encode(&out, picture)
	}
	return out.Bytes(), err
}

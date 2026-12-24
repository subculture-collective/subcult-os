package app

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

const secretPlace = "52.5200N 13.4050E"

func testPicture() *image.Paletted {
	picture := image.NewPaletted(image.Rect(0, 0, 40, 30), color.Palette{color.Black, color.White, color.RGBA{200, 30, 90, 255}})
	for i := range picture.Pix {
		picture.Pix[i] = uint8(i * i % 3)
	}
	return picture
}

func pngPicture(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, testPicture()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func jpegSegment(marker byte, body string) []byte {
	return append([]byte{0xFF, marker, byte((len(body) + 2) >> 8), byte(len(body) + 2)}, body...)
}

// exifWithTurn has the turn after another entry, in either byte order, and the place at the end.
func exifWithTurn(order binary.AppendByteOrder, turn uint16) string {
	mark := "MM"
	if order == binary.AppendByteOrder(binary.LittleEndian) {
		mark = "II"
	}
	body := order.AppendUint32(order.AppendUint16([]byte(mark), 42), 8)
	body = order.AppendUint16(body, 2)
	body = order.AppendUint32(order.AppendUint32(order.AppendUint16(order.AppendUint16(body, 0x010F), 2), 4), 0)
	body = order.AppendUint16(order.AppendUint16(order.AppendUint32(order.AppendUint16(order.AppendUint16(body, 0x0112), 3), 1), turn), 0)
	return "Exif\x00\x00" + string(order.AppendUint32(body, 0)) + secretPlace
}

func samePixels(t *testing.T, before, after []byte) {
	t.Helper()
	want, _, err := image.Decode(bytes.NewReader(before))
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := image.Decode(bytes.NewReader(after))
	if err != nil {
		t.Fatalf("the cleaned picture cannot be read: %v", err)
	}
	if got.Bounds() != want.Bounds() {
		t.Fatalf("size %v, want %v", got.Bounds(), want.Bounds())
	}
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			if got.At(x, y) != want.At(x, y) {
				t.Fatalf("pixel %d,%d changed", x, y)
			}
		}
	}
}

func clean(t *testing.T, in []byte, wantType string) []byte {
	t.Helper()
	if !bytes.Contains(in, []byte(secretPlace)) {
		t.Fatal("the test picture holds no secret")
	}
	out, contentType, err := cleanPicture(in)
	if err != nil || contentType != wantType {
		t.Fatalf("%s, %v", contentType, err)
	}
	if bytes.Contains(out, []byte(secretPlace)) {
		t.Fatal("the place is still in the picture")
	}
	again, _, err := cleanPicture(out)
	if err != nil || !bytes.Equal(again, out) {
		t.Fatalf("cleaning a clean picture changes it: %v", err)
	}
	return out
}

func TestPicturesLoseWhereTheyWereTaken(t *testing.T) {
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, testPicture(), nil); err != nil {
		t.Fatal(err)
	}
	for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
		in := append([]byte{}, plain.Bytes()[:2]...)
		in = append(in, jpegSegment(0xE1, exifWithTurn(order, 6))...)
		in = append(in, jpegSegment(0xE1, "http://ns.adobe.com/xap/1.0/\x00"+secretPlace)...)
		in = append(in, jpegSegment(0xE2, "MPF\x00"+secretPlace)...)
		in = append(in, jpegSegment(0xE2, "ICC_PROFILE\x00colors")...)
		in = append(in, jpegSegment(0xED, secretPlace)...)
		in = append(in, jpegSegment(0xFE, secretPlace)...)
		in = append(in, plain.Bytes()[2:]...)
		in = append(in, secretPlace...) // After the end, as phones add a second picture.
		out := clean(t, in, "image/jpeg")
		samePixels(t, plain.Bytes(), out)
		if !bytes.Contains(out, []byte("ICC_PROFILE\x00colors")) {
			t.Error("the colors are gone")
		}
		if at := bytes.Index(out, []byte("Exif\x00\x00")); at < 0 || exifTurn(out[at+6:]) != 6 {
			t.Error("the picture lost its turn")
		}
	}

	var portable bytes.Buffer
	if err := png.Encode(&portable, testPicture()); err != nil {
		t.Fatal(err)
	}
	chunk := func(kind, body string) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
		out = append(out, kind+body...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE([]byte(kind+body)))
	}
	const header = 8 + 25
	in := append([]byte{}, portable.Bytes()[:header]...)
	for _, kind := range []string{"eXIf", "tEXt", "iTXt", "zTXt", "prVt"} {
		in = append(in, chunk(kind, secretPlace)...)
	}
	in = append(append(in, portable.Bytes()[header:]...), secretPlace...)
	samePixels(t, portable.Bytes(), clean(t, in, "image/png"))

	var moving bytes.Buffer
	if err := gif.EncodeAll(&moving, &gif.GIF{Image: []*image.Paletted{testPicture(), testPicture()}, Delay: []int{10, 20}}); err != nil {
		t.Fatal(err)
	}
	comment := append(append([]byte{0x21, 0xFE, byte(len(secretPlace))}, secretPlace...), 0)
	screen := 13 + 3<<(moving.Bytes()[10]&7+1)
	if moving.Bytes()[10]&0x80 == 0 {
		screen = 13
	}
	in = append(append([]byte{}, moving.Bytes()[:screen]...), comment...)
	in = append(append(in, moving.Bytes()[screen:]...), secretPlace...)
	out := clean(t, in, "image/gif")
	if frames, err := gif.DecodeAll(bytes.NewReader(out)); err != nil || len(frames.Image) != 2 || frames.Delay[1] != 20 {
		t.Fatalf("the animation changed: %v", err)
	}
	samePixels(t, moving.Bytes(), out)

	riff := func(chunks ...string) []byte {
		body := "WEBP"
		for _, chunk := range chunks {
			body += chunk
		}
		return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
	}
	part := func(kind, body string) string {
		out := kind + string(binary.LittleEndian.AppendUint32(nil, uint32(len(body)))) + body
		if len(body)%2 == 1 {
			out += "\x00"
		}
		return out
	}
	pixels := part("VP8 ", "pixels!")
	out = clean(t, riff(part("VP8X", "\x3c\x00\x00\x00123456"), pixels, part("EXIF", secretPlace), part("XMP ", secretPlace)), "image/webp")
	if want := riff(part("VP8X", "\x30\x00\x00\x00123456"), pixels); !bytes.Equal(out, want) {
		t.Fatalf("webp = %q, want %q", out, want)
	}
}

func TestOnlyPicturesAreAccepted(t *testing.T) {
	var whole bytes.Buffer
	if err := png.Encode(&whole, testPicture()); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string][]byte{
		"nothing": nil, "text": []byte("image-bytes"), "a page": []byte("<!doctype html><script>alert(1)</script>"),
		"a drawing": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "half a png": whole.Bytes()[:whole.Len()/2],
		"a jpeg without pixels": []byte("\xff\xd8\xff\xe0\x00\x04ab"), "a gif without pixels": []byte("GIF89a"), "a webp without pixels": []byte("RIFF\x04\x00\x00\x00WEBPVP8 "),
	} {
		if _, _, err := cleanPicture(in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// A file can claim any length anywhere, so nothing may read outside it.
func FuzzCleanPicture(f *testing.F) {
	var j, p, g bytes.Buffer
	_ = jpeg.Encode(&j, testPicture(), nil)
	_ = png.Encode(&p, testPicture())
	_ = gif.Encode(&g, testPicture(), nil)
	exif := append(append(append([]byte{}, j.Bytes()[:2]...), jpegSegment(0xE1, exifWithTurn(binary.LittleEndian, 3))...), j.Bytes()[2:]...)
	for _, seed := range [][]byte{j.Bytes(), exif, p.Bytes(), g.Bytes(), []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x000123456789")} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		if out, _, err := cleanPicture(in); err == nil && len(out) > len(in)+64 {
			t.Fatalf("%d bytes became %d", len(in), len(out))
		}
	})
}

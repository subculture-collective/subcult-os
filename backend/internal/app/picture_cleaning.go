package app

import (
	"bytes"
	"encoding/binary"
	"net/http"
)

var errUnreadablePicture = refuse(http.StatusBadRequest, "The picture must be a JPEG, PNG, WebP or GIF file.")

// cleanPicture copies a picture without what a camera or an editor wrote into it, such as
// the place where it was taken, and names its type. It does not touch the pixels. Only the
// turn of a JPEG stays, because a phone relies on it.
func cleanPicture(in []byte) (out []byte, contentType string, err error) {
	contentType = http.DetectContentType(in)
	ok := false
	switch contentType {
	case "image/jpeg":
		out, ok = cleanJPEG(in)
	case "image/png":
		out, ok = cleanPNG(in)
	case "image/webp":
		out, ok = cleanWebP(in)
	case "image/gif":
		out, ok = cleanGIF(in)
	}
	if !ok {
		return nil, "", errUnreadablePicture
	}
	return out, contentType, nil
}

func cleanJPEG(in []byte) ([]byte, bool) {
	const exif, icc = "Exif\x00\x00", "ICC_PROFILE\x00"
	out := append(make([]byte, 0, len(in)), in[:2]...)
	for at := 2; at+4 <= len(in); {
		if in[at] != 0xFF {
			return nil, false
		}
		marker := in[at+1]
		switch {
		case marker == 0xFF: // Padding.
			at++
			continue
		case marker == 0x01 || marker >= 0xD0 && marker <= 0xD7: // These have no length.
			out, at = append(out, in[at:at+2]...), at+2
			continue
		case marker == 0xD9:
			return append(out, 0xFF, 0xD9), true
		}
		end := at + 2 + int(binary.BigEndian.Uint16(in[at+2:]))
		if end < at+4 || end > len(in) {
			return nil, false
		}
		body := in[at+4 : end]
		switch {
		case marker == 0xE1 && bytes.HasPrefix(body, []byte(exif)):
			if turn := exifTurn(body[len(exif):]); turn > 1 {
				out = append(out, 0xFF, 0xE1, 0, 34)
				out = append(out, exif+"MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00"...)
				out = append(out, turn, 0, 0, 0, 0, 0, 0)
			}
		case marker == 0xE2 && !bytes.HasPrefix(body, []byte(icc)):
		case marker == 0xE1, marker > 0xE2 && marker < 0xEE, marker == 0xEF, marker == 0xFE:
		default:
			// JFIF, colors and everything that the picture itself needs.
			out = append(out, in[at:end]...)
		}
		at = end
		if marker == 0xDA { // The pixels run until the next marker.
			for at+1 < len(in) && (in[at] != 0xFF || in[at+1] == 0 || in[at+1] >= 0xD0 && in[at+1] <= 0xD7) {
				at++
			}
			out = append(out, in[end:at]...)
			if at+4 > len(in) { // The end, or a file that was cut off in its pixels.
				return append(out, 0xFF, 0xD9), true
			}
		}
	}
	return nil, false
}

// exifTurn reads how the camera was held, from 1 to 8, or 0.
func exifTurn(tiff []byte) byte {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	at := uint64(order.Uint32(tiff[4:]))
	if at+2 > uint64(len(tiff)) {
		return 0
	}
	entries := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == 0x0112 {
			if turn := order.Uint16(entries[8:]); turn <= 8 {
				return byte(turn)
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}

func cleanPNG(in []byte) ([]byte, bool) {
	out := append(make([]byte, 0, len(in)), in[:8]...)
	for at := 8; at+12 <= len(in); {
		end := uint64(at) + 12 + uint64(binary.BigEndian.Uint32(in[at:]))
		if end > uint64(len(in)) {
			return nil, false
		}
		kind := string(in[at+4 : at+8])
		switch kind {
		case "IHDR", "PLTE", "IDAT", "IEND", "tRNS", "gAMA", "cHRM", "sRGB", "iCCP", "cICP", "sBIT", "bKGD", "pHYs", "acTL", "fcTL", "fdAT":
			out = append(out, in[at:end]...)
		}
		if kind == "IEND" {
			return out, true
		}
		at = int(end)
	}
	return nil, false
}

func cleanWebP(in []byte) ([]byte, bool) {
	out := append(make([]byte, 0, len(in)), in[:12]...)
	for at := 12; at+8 <= len(in); {
		size := uint64(binary.LittleEndian.Uint32(in[at+4:]))
		end := uint64(at) + 8 + size + size%2
		if end > uint64(len(in)) {
			return nil, false
		}
		start := len(out)
		switch string(in[at : at+4]) {
		case "VP8X":
			if size < 10 {
				return nil, false
			}
			out = append(out, in[at:end]...)
			out[start+8] &^= 0x08 | 0x04 // It no longer has EXIF or XMP data.
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", "ICCP":
			out = append(out, in[at:end]...)
		}
		at = int(end)
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, len(out) > 12
}

func cleanGIF(in []byte) ([]byte, bool) {
	colors := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	// blocks returns where the data blocks that start at `at` end, or -1.
	blocks := func(at int) int {
		for at < len(in) {
			size := int(in[at])
			at += 1 + size
			if size == 0 {
				return at
			}
		}
		return -1
	}
	if len(in) < 13 {
		return nil, false
	}
	at := 13 + colors(in[10])
	if at > len(in) {
		return nil, false
	}
	out := append(make([]byte, 0, len(in)), in[:at]...)
	for at < len(in) {
		end, keep := -1, true
		switch in[at] {
		case 0x3B:
			return append(out, 0x3B), true
		case 0x21:
			if at+2 > len(in) {
				return nil, false
			}
			end = blocks(at + 2)
			// How long a frame stays, and how often the animation runs.
			keep = in[at+1] == 0xF9 || in[at+1] == 0xFF && bytes.HasPrefix(in[at+2:], []byte("\x0bNETSCAPE2.0"))
		case 0x2C:
			if at+10 > len(in) {
				return nil, false
			}
			end = blocks(at + 10 + colors(in[at+9]) + 1)
		}
		if end < 0 {
			return nil, false
		}
		if keep {
			out = append(out, in[at:end]...)
		}
		at = end
	}
	return nil, false
}

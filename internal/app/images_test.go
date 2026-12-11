package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"

	"golang.org/x/image/bmp"
)

// Every format the app takes for a picture decodes.
func TestDecodePicture(t *testing.T) {
	// A WebP of one pixel, which Go has no encoder to make.
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	encoded := func(encode func(*bytes.Buffer) error) string {
		var buf bytes.Buffer
		if err := encode(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	jpg := encoded(func(b *bytes.Buffer) error { return jpeg.Encode(b, img, nil) })
	pictures := map[string]string{
		".png":  encoded(func(b *bytes.Buffer) error { return png.Encode(b, img) }),
		".jpg":  jpg,
		".jpeg": jpg,
		".gif":  encoded(func(b *bytes.Buffer) error { return gif.Encode(b, img, nil) }),
		".bmp":  encoded(func(b *bytes.Buffer) error { return bmp.Encode(b, img) }),
		".webp": string(webp),
		".svg":  `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`,
	}
	for _, ext := range slices.Concat(bitmapExts, vectorExts) {
		src, note := decodePicture("picture"+ext, pictures[ext])
		if src == nil || note != "" {
			t.Errorf("%s does not decode: %q", ext, note)
			continue
		}
		if size := pictureSize(src); size != "1 × 1" {
			t.Errorf("%s is %s, want 1 × 1", ext, size)
		}
	}
}

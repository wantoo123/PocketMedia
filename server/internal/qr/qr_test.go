package qr

import (
	"bytes"
	"image/png"
	"testing"
)

func TestImage(t *testing.T) {
	img, err := Image("http://192.168.1.10:7788/?t=ABCDEFGHIJKLMNOPQRSTUVWXYZ", 300)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() < 240 || img.Bounds().Dx() > 320 {
		t.Fatalf("size = %d", img.Bounds().Dx())
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() == 0 {
		t.Fatal("empty png")
	}
	if _, err := Image("", 300); err == nil {
		t.Fatal("empty content should fail")
	}
}

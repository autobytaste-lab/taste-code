// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestOptimizeImageAttachmentDataResizesLargeImages(t *testing.T) {
	var input bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, maxInlineImageEdge+256, 64))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 128, A: 255})
		}
	}
	if err := png.Encode(&input, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	optimized, mediaType := optimizeImageAttachmentData(input.Bytes(), "image/png")
	if mediaType != "image/jpeg" {
		t.Fatalf("mediaType = %q, want image/jpeg", mediaType)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(optimized))
	if err != nil {
		t.Fatalf("decode optimized image config: %v", err)
	}
	if cfg.Width > maxInlineImageEdge || cfg.Height > maxInlineImageEdge {
		t.Fatalf("optimized dimensions = %dx%d, want max edge <= %d", cfg.Width, cfg.Height, maxInlineImageEdge)
	}
}

func TestResolveAttachmentBlockOptimizesLargeImageBeforeBase64(t *testing.T) {
	var input bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, maxInlineImageEdge+128, 32))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 200, A: 255})
		}
	}
	if err := png.Encode(&input, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	path := filepath.Join(t.TempDir(), "large.png")
	if err := os.WriteFile(path, input.Bytes(), 0600); err != nil {
		t.Fatalf("write temp image: %v", err)
	}

	resolved, err := resolveAttachmentBlock(types.ContentBlock{
		Type:      "image",
		Path:      path,
		MediaType: "image/png",
		FileName:  "large.png",
	})
	if err != nil {
		t.Fatalf("resolveAttachmentBlock returned error: %v", err)
	}
	if resolved.MediaType != "image/jpeg" {
		t.Fatalf("resolved.MediaType = %q, want image/jpeg", resolved.MediaType)
	}
	decoded, err := base64.StdEncoding.DecodeString(resolved.Data)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(decoded))
	if err != nil {
		t.Fatalf("decode resolved image config: %v", err)
	}
	if cfg.Width > maxInlineImageEdge || cfg.Height > maxInlineImageEdge {
		t.Fatalf("resolved image dimensions = %dx%d, want max edge <= %d", cfg.Width, cfg.Height, maxInlineImageEdge)
	}
}

func TestResolveAttachmentBlockRejectsOversizeNonImageAttachment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.txt")
	data := bytes.Repeat([]byte("x"), maxInlineAttachmentBytes+1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	_, err := resolveAttachmentBlock(types.ContentBlock{
		Type:      "file",
		Path:      path,
		MediaType: "text/plain",
		FileName:  "huge.txt",
	})
	if err == nil {
		t.Fatal("resolveAttachmentBlock returned nil error for oversize file")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("error = %q, want too large", err.Error())
	}
}

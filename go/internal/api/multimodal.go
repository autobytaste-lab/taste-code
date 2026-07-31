// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	maxInlineAttachmentBytes = 25 * 1024 * 1024
	maxInlineImageBytes      = 4 * 1024 * 1024
	maxInlineImageEdge       = 1568
	inlineImageJPEGQuality   = 85
)

type resolvedAttachmentBlock struct {
	Kind      string
	Path      string
	FileName  string
	MediaType string
	Data      string
}

// anthropicContentFromBlocks implements the anthropic content from blocks operation.
func anthropicContentFromBlocks(blocks []types.ContentBlock) interface{} {
	content := make([]map[string]interface{}, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if block.Text != "" {
				content = append(content, map[string]interface{}{"type": "text", "text": block.Text})
			}
		case "image", "video", "file":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "text", "text": attachmentFallbackText(block, err)})
				continue
			}
			source := map[string]interface{}{
				"type":       "base64",
				"media_type": resolved.MediaType,
				"data":       resolved.Data,
			}
			if resolved.Kind == "image" {
				content = append(content, map[string]interface{}{"type": "image", "source": source})
			} else {
				item := map[string]interface{}{"type": "document", "source": source}
				if resolved.FileName != "" {
					item["title"] = resolved.FileName
				}
				content = append(content, item)
			}
		}
	}
	if len(content) == 0 {
		return ""
	}
	return content
}

// openAIChatContentFromBlocks implements the open ai chat content from blocks operation.
func openAIChatContentFromBlocks(blocks []types.ContentBlock) interface{} {
	if !blocksHaveAttachments(blocks) {
		return textFromBlocks(blocks)
	}
	content := make([]map[string]interface{}, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if block.Text != "" {
				content = append(content, map[string]interface{}{"type": "text", "text": block.Text})
			}
		case "image":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{
				"type": "image_url",
				"image_url": map[string]interface{}{
					"url": dataURL(resolved.MediaType, resolved.Data),
				},
			})
		case "video":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{
				"type": "video_url",
				"video_url": map[string]interface{}{
					"url": dataURL(resolved.MediaType, resolved.Data),
				},
			})
		case "file":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{
				"type": "text",
				"text": fmt.Sprintf("Attached file %s (%s), base64 data URL:\n%s", resolved.FileName, resolved.MediaType, dataURL(resolved.MediaType, resolved.Data)),
			})
		}
	}
	if len(content) == 0 {
		return ""
	}
	return content
}

// openAIResponsesContentFromBlocks implements the open ai responses content from blocks operation.
func openAIResponsesContentFromBlocks(blocks []types.ContentBlock) interface{} {
	if !blocksHaveAttachments(blocks) {
		return textFromBlocks(blocks)
	}
	content := make([]map[string]interface{}, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if block.Text != "" {
				content = append(content, map[string]interface{}{"type": "input_text", "text": block.Text})
			}
		case "image":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "input_text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{"type": "input_image", "image_url": dataURL(resolved.MediaType, resolved.Data)})
		case "video":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "input_text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{
				"type":      "input_video",
				"video_url": dataURL(resolved.MediaType, resolved.Data),
			})
		case "file":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				content = append(content, map[string]interface{}{"type": "input_text", "text": attachmentFallbackText(block, err)})
				continue
			}
			content = append(content, map[string]interface{}{
				"type":      "input_file",
				"filename":  resolved.FileName,
				"file_data": dataURL(resolved.MediaType, resolved.Data),
			})
		}
	}
	if len(content) == 0 {
		return ""
	}
	return content
}

// blocksHaveAttachments implements the blocks have attachments operation.
func blocksHaveAttachments(blocks []types.ContentBlock) bool {
	for _, block := range blocks {
		if block.Type == "image" || block.Type == "video" || block.Type == "file" {
			return true
		}
	}
	return false
}

// textFromBlocks implements the text from blocks operation.
func textFromBlocks(blocks []types.ContentBlock) string {
	var out strings.Builder
	for _, block := range blocks {
		if block.Type == "text" {
			out.WriteString(block.Text)
		}
	}
	return out.String()
}

// resolveAttachmentBlock implements the resolve attachment block operation.
func resolveAttachmentBlock(block types.ContentBlock) (resolvedAttachmentBlock, error) {
	path := strings.TrimSpace(block.Path)
	if path == "" {
		return resolvedAttachmentBlock{}, fmt.Errorf("missing path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return resolvedAttachmentBlock{}, err
	}
	mediaType := strings.TrimSpace(block.MediaType)
	if mediaType == "" {
		mediaType = mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	}
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	fileName := strings.TrimSpace(block.FileName)
	if fileName == "" {
		fileName = filepath.Base(path)
	}
	optimizedData, optimizedMediaType, err := optimizeAttachmentData(block, data, mediaType)
	if err != nil {
		return resolvedAttachmentBlock{}, err
	}
	return resolvedAttachmentBlock{
		Kind:      block.Type,
		Path:      path,
		FileName:  fileName,
		MediaType: optimizedMediaType,
		Data:      base64.StdEncoding.EncodeToString(optimizedData),
	}, nil
}

func optimizeAttachmentData(block types.ContentBlock, data []byte, mediaType string) ([]byte, string, error) {
	if block.Type == "image" {
		optimized, optimizedMediaType := optimizeImageAttachmentData(data, mediaType)
		if len(optimized) > maxInlineAttachmentBytes {
			return nil, "", fmt.Errorf("attachment too large after optimization: %d bytes", len(optimized))
		}
		return optimized, optimizedMediaType, nil
	}
	if len(data) > maxInlineAttachmentBytes {
		return nil, "", fmt.Errorf("attachment too large to inline: %d bytes", len(data))
	}
	return data, mediaType, nil
}

func optimizeImageAttachmentData(data []byte, mediaType string) ([]byte, string) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return data, mediaType
	}
	overMaxEdge := config.Width > maxInlineImageEdge || config.Height > maxInlineImageEdge
	if !overMaxEdge && len(data) <= maxInlineImageBytes {
		return data, mediaType
	}

	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data, mediaType
	}
	resized := resizeImageToMaxEdge(decoded, maxInlineImageEdge)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, resized, &jpeg.Options{Quality: inlineImageJPEGQuality}); err != nil {
		return data, mediaType
	}
	encoded := out.Bytes()
	if !overMaxEdge && len(encoded) >= len(data) && len(data) <= maxInlineAttachmentBytes {
		return data, mediaType
	}
	return encoded, "image/jpeg"
}

func resizeImageToMaxEdge(src image.Image, maxEdge int) image.Image {
	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 || maxEdge <= 0 {
		return src
	}
	if width <= maxEdge && height <= maxEdge {
		return src
	}
	scale := float64(maxEdge) / float64(width)
	if height > width {
		scale = float64(maxEdge) / float64(height)
	}
	dstW := int(float64(width) * scale)
	dstH := int(float64(height) * scale)
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := bounds.Min.Y + int(float64(y)*float64(height)/float64(dstH))
		for x := 0; x < dstW; x++ {
			sx := bounds.Min.X + int(float64(x)*float64(width)/float64(dstW))
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// dataURL implements the data url operation.
func dataURL(mediaType, data string) string {
	return "data:" + mediaType + ";base64," + data
}

// attachmentFallbackText implements the attachment fallback text operation.
func attachmentFallbackText(block types.ContentBlock, err error) string {
	label := "file"
	switch block.Type {
	case "image":
		label = "image"
	case "video":
		label = "video"
	}
	path := strings.TrimSpace(block.Path)
	if path == "" {
		path = "<missing path>"
	}
	return fmt.Sprintf("Attached %s could not be loaded: %s (%v)", label, path, err)
}

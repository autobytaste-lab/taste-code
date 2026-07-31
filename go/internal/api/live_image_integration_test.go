// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestLiveOpenAIImageUnderstanding(t *testing.T) {
	if os.Getenv("TASTECODE_LIVE_LLM_IMAGE_TEST") != "1" {
		t.Skip("set TASTECODE_LIVE_LLM_IMAGE_TEST=1 to run the live image-understanding integration test")
	}

	providerType := firstNonEmptyString(os.Getenv("TASTECODE_LIVE_LLM_IMAGE_PROVIDER"), "openai")
	providerID := "live-" + strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(providerType)) + "-image"
	model := firstNonEmptyString(os.Getenv("TASTECODE_LIVE_LLM_IMAGE_MODEL"), os.Getenv("VLLM_TEST_MODEL"), "gpt-4.1-mini")
	openAIAPI := firstNonEmptyString(os.Getenv("TASTECODE_LIVE_LLM_OPENAI_API"), "chat_completions")
	baseURL := firstNonEmptyString(os.Getenv("TASTECODE_LIVE_LLM_IMAGE_BASE_URL"), os.Getenv("VLLM_TEST_URL"), os.Getenv("VLLM_BASE_URL"), os.Getenv("OPENAI_BASE_URL"))
	authMode := strings.TrimSpace(os.Getenv("TASTECODE_LIVE_LLM_IMAGE_AUTH"))
	if valueLooksVLLM(providerType) || valueLooksVLLMGoAI(providerType) {
		if authMode == "" && strings.TrimSpace(os.Getenv("VLLM_API_KEY")) == "" {
			authMode = "none"
		}
		if model == "gpt-4.1-mini" {
			model = firstNonEmptyString(os.Getenv("VLLM_TEST_MODEL"), "local")
		}
		if baseURL == "" {
			baseURL = "http://127.0.0.1:8000/v1"
		}
	} else if strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) == "" {
		t.Skip("OPENAI_API_KEY is required for the live OpenAI image-understanding integration test")
	}

	apiKey := ""
	if valueLooksVLLM(providerType) || valueLooksVLLMGoAI(providerType) {
		apiKey = firstNonEmptyString(os.Getenv("TASTECODE_LIVE_LLM_IMAGE_API_KEY"), os.Getenv("VLLM_API_KEY"))
	}

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:      providerType,
					BaseURL:   baseURL,
					APIKey:    apiKey,
					Auth:      authMode,
					OpenAIAPI: openAIAPI,
				},
			},
			Model: &model,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	imagePath := writeLiveImageUnderstandingPNG(t)
	t.Logf("live image understanding provider=%s model=%s base_url=%s openai_api=%s image=%s", providerType, model, baseURL, openAIAPI, imagePath)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	answer, err := client.GenerateText(ctx, []types.ConversationMessage{
		types.NewUserBlocks([]types.ContentBlock{
			types.NewTextBlock("Look at the image. Answer with exactly one lowercase color word: red, blue, green, or yellow. What color is the large square?"),
			types.NewImageBlock(imagePath),
		}),
	}, SendOptions{MaxTokens: 512})
	if err != nil {
		t.Fatalf("GenerateText error: %v", err)
	}

	normalized := strings.ToLower(strings.TrimSpace(answer))
	t.Logf("live image understanding answer = %q", answer)
	if !strings.Contains(normalized, "red") {
		t.Fatalf("image understanding answer = %q, want it to identify the large square as red", answer)
	}
}

func writeLiveImageUnderstandingPNG(t *testing.T) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(30, 30, 130, 130), &image.Uniform{C: color.RGBA{R: 230, G: 20, B: 20, A: 255}}, image.Point{}, draw.Src)

	path := filepath.Join(t.TempDir(), "red-square.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create test image: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode test image: %v", err)
	}
	return path
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

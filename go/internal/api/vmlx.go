// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

const (
	// DefaultVMLXBaseURL is vMLX's documented OpenAI-compatible API base URL.
	DefaultVMLXBaseURL       = "http://localhost:8000/v1"
	DefaultVMLXModel         = "local"
	DefaultVMLXClientVersion = "tastecode-go"
)

// shouldPreferVMLXAPI implements the should prefer vmlxapi operation.
func shouldPreferVMLXAPI(cfg *config.RuntimeConfig, named *config.ProviderEndpointConfig) bool {
	if cfg == nil {
		return false
	}
	if cfg.FeatureConfig.DefaultProvider != nil && valueLooksVMLX(*cfg.FeatureConfig.DefaultProvider) {
		return true
	}
	if named != nil {
		return valueLooksVMLX(named.Type)
	}
	return false
}

// valueLooksVMLX implements the value looks vmlx operation.
func valueLooksVMLX(value string) bool {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-")) {
	case "vmlx", "mlx-studio", "mlxstudio", "vllm-mlx":
		return true
	default:
		return false
	}
}

// vmlxBaseURLEnvValue implements the vmlx base url env value operation.
func vmlxBaseURLEnvValue() string {
	for _, env := range []string{"VMLX_BASE_URL", "MLX_STUDIO_BASE_URL"} {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value
		}
	}
	return ""
}

// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// NewMCPServer creates an MCP server with pronunciation tools registered.
func NewMCPServer(name, version string, svc PronunciationService) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(name, version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
	registerStatusTools(s, svc)
	registerAnalysisTools(s, svc)
	return s
}

func boolPtr(value bool) *bool { return &value }

func readOnlyAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	})
}

func modelAnalysisAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(false),
		OpenWorldHint:   boolPtr(true),
	})
}

func registerStatusTools(s *mcpserver.MCPServer, svc PronunciationService) {
	s.AddTool(mcp.NewTool(
		"pronunciation_status",
		mcp.WithDescription("Inspect pronunciation MCP configuration, local FastAPI endpoint, and credential presence without exposing token values."),
		readOnlyAnnotation(),
	), mcpStatusHandler(svc))
}

func registerAnalysisTools(s *mcpserver.MCPServer, svc PronunciationService) {
	s.AddTool(mcp.NewTool(
		"pronunciation_check",
		modelAnalysisOptions()...,
	), mcpCheckHandler(svc))
}

func modelAnalysisOptions() []mcp.ToolOption {
	return []mcp.ToolOption{
		mcp.WithDescription(
			"Pronunciation teaching/checking tool: ask the user to speak a short target sentence, then analyze their recorded WAV/FLAC/MP3/M4A audio with the local pronunciation model. Provide expected_text for score, incorrect words, and coaching recommendations.",
		),
		mcp.WithString("audio_path", mcp.Description("Path to a local audio file. Relative paths resolve under TASTECODE_CWD, then TASTECODE_WORKSPACE. Supports .wav, .flac, .mp3, and phone .m4a/.aac files when the local API has ffmpeg.")),
		mcp.WithString("audio_base64", mcp.Description("Base64-encoded audio bytes. Use instead of audio_path for recorded audio captured in-memory; set content_type for .m4a/.aac bytes.")),
		mcp.WithString("expected_text", mcp.Description("Short reference sentence the user was asked to speak. Required for pronunciation score and teaching feedback.")),
		mcp.WithString("content_type", mcp.Description("Audio MIME type such as audio/wav, audio/flac, audio/mpeg, audio/m4a, audio/mp4, or application/octet-stream.")),
		mcp.WithString("language", mcp.Description("Optional BCP-47 language hint for reporting; the configured model determines actual language support.")),
		modelAnalysisAnnotation(),
	}
}

func mcpStatusHandler(svc PronunciationService) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return okResult(svc.Status("stdio"))
	}
}

func mcpCheckHandler(svc PronunciationService) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		svcReq := PronunciationCheckRequest{
			AudioPath:    req.GetString("audio_path", ""),
			AudioBase64:  req.GetString("audio_base64", ""),
			ExpectedText: req.GetString("expected_text", ""),
			ContentType:  req.GetString("content_type", ""),
			Language:     req.GetString("language", ""),
		}
		result := svc.Check(ctx, svcReq)
		if result.Error != nil {
			return errorResult(result.ErrorCode, result.Error.Error())
		}
		data := map[string]any{
			"assessment":        result.Assessment,
			"assessment_source": "python",
		}
		if svcReq.Language != "" {
			data["language"] = svcReq.Language
		}
		return okResult(data)
	}
}

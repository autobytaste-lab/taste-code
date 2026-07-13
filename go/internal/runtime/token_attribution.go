// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const maxTokenAttributionTopBlocks = 5

type tokenAttribution struct {
	TotalTokens            int
	MessageCount           int
	BlockCount             int
	ByRole                 map[string]int
	ByBlockType            map[string]int
	ToolUseTokensByTool    map[string]int
	ToolResultTokensByTool map[string]int
	TopBlocks              []tokenAttributionBlock
}

type tokenAttributionBlock struct {
	MessageIndex int
	BlockIndex   int
	Role         string
	BlockType    string
	ToolName     string
	Tokens       int
}

func tokenAttributionForMessages(messages []types.ConversationMessage, totalTokens int) tokenAttribution {
	attrs := tokenAttribution{
		TotalTokens:            totalTokens,
		MessageCount:           len(messages),
		ByRole:                 map[string]int{},
		ByBlockType:            map[string]int{},
		ToolUseTokensByTool:    map[string]int{},
		ToolResultTokensByTool: map[string]int{},
	}
	var top []tokenAttributionBlock
	for messageIndex, msg := range messages {
		role := string(msg.Role)
		roleOverhead := messageRoleOverheadTokens(msg.Role)
		attrs.ByRole[role] += roleOverhead
		for blockIndex, block := range msg.Blocks {
			blockType := strings.TrimSpace(block.Type)
			if blockType == "" {
				blockType = "unknown"
			}
			tokens := estimateBlockTokens(block)
			attrs.BlockCount++
			attrs.ByRole[role] += tokens
			attrs.ByBlockType[blockType] += tokens
			toolName := strings.TrimSpace(block.ToolName)
			switch block.Type {
			case "tool_use":
				attrs.ToolUseTokensByTool[toolName] += tokens
			case "tool_result":
				attrs.ToolResultTokensByTool[toolName] += tokens
			}
			if tokens > 0 {
				top = append(top, tokenAttributionBlock{
					MessageIndex: messageIndex,
					BlockIndex:   blockIndex,
					Role:         role,
					BlockType:    blockType,
					ToolName:     toolName,
					Tokens:       tokens,
				})
			}
		}
	}
	sort.SliceStable(top, func(i, j int) bool {
		if top[i].Tokens == top[j].Tokens {
			if top[i].MessageIndex == top[j].MessageIndex {
				return top[i].BlockIndex < top[j].BlockIndex
			}
			return top[i].MessageIndex < top[j].MessageIndex
		}
		return top[i].Tokens > top[j].Tokens
	})
	if len(top) > maxTokenAttributionTopBlocks {
		top = top[:maxTokenAttributionTopBlocks]
	}
	attrs.TopBlocks = top
	return attrs
}

func (a tokenAttribution) traceAttrs() map[string]interface{} {
	return map[string]interface{}{
		"total_tokens":                 a.TotalTokens,
		"message_count":                a.MessageCount,
		"block_count":                  a.BlockCount,
		"tokens_by_role":               a.ByRole,
		"tokens_by_block_type":         a.ByBlockType,
		"tool_use_tokens_by_tool":      a.ToolUseTokensByTool,
		"tool_result_tokens_by_tool":   a.ToolResultTokensByTool,
		"top_blocks":                   tokenAttributionTopBlockAttrs(a.TopBlocks),
		"top_block_count":              len(a.TopBlocks),
		"top_block_content_available":  false,
		"top_block_content_redactions": len(a.TopBlocks),
	}
}

func tokenAttributionTopBlockAttrs(blocks []tokenAttributionBlock) []map[string]interface{} {
	if len(blocks) == 0 {
		return nil
	}
	attrs := make([]map[string]interface{}, 0, len(blocks))
	for _, block := range blocks {
		item := map[string]interface{}{
			"message_index": block.MessageIndex,
			"block_index":   block.BlockIndex,
			"role":          block.Role,
			"block_type":    block.BlockType,
			"tokens":        block.Tokens,
		}
		if block.ToolName != "" {
			item["tool_name"] = block.ToolName
		}
		attrs = append(attrs, item)
	}
	return attrs
}

func estimateBlockTokens(block types.ContentBlock) int {
	chars := 0
	switch block.Type {
	case "text", "reasoning":
		chars = len(block.Text)
	case "tool_use":
		chars = len(block.ToolName) + len(block.ToolInput)
	case "tool_result":
		chars = len(block.ToolName) + len(block.Output)
	case "image", "file":
		chars = len(block.Path) + len(block.MediaType) + len(block.FileName)
	default:
		chars = len(block.Text) + len(block.Output) + len(block.ToolName) + len(block.ToolInput) + len(block.Path) + len(block.FileName)
	}
	return estimateCharsAsTokens(chars)
}

func estimateCharsAsTokens(chars int) int {
	if chars <= 0 {
		return 0
	}
	return chars / 4
}

func messageRoleOverheadTokens(role types.MessageRole) int {
	switch role {
	case types.MessageRoleUser, types.MessageRoleAssistant:
		return 3
	case types.MessageRoleTool:
		return 5
	default:
		return 0
	}
}

func estimateToolSchemaTokens(tools []api.ToolDef) int {
	if len(tools) == 0 {
		return 0
	}
	data, err := json.Marshal(tools)
	if err != nil {
		return 0
	}
	return estimateCharsAsTokens(len(data))
}

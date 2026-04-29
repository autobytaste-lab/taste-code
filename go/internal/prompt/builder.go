// PromptBuilder assembles system prompts from a base template plus contextual information via ContextProvider interface (git branch, status, file tree, workspace info). Configurable max token budget for prompt length control.
package prompt

import (
	"fmt"
	"strings"
	"time"
)

// PromptBuilder constructs system prompts for AI conversations.
type PromptBuilder struct {
	systemPrompt string
	context      ContextProvider
	maxTokens    int
}

// ContextProvider supplies contextual information for prompt construction.
type ContextProvider interface {
	GetGitBranch() (string, error)
	GetGitStatus() (string, error)
	GetFileTree(root string) (string, error)
	GetRecentFiles(limit int) ([]string, error)
	GetWorkspaceInfo() (string, error)
}

// NewPromptBuilder creates a prompt builder with the given system prompt.
func NewPromptBuilder(systemPrompt string, ctx ContextProvider) *PromptBuilder {
	return &PromptBuilder{
		systemPrompt: systemPrompt,
		context:      ctx,
		maxTokens:    4096,
	}
}

// Build constructs a complete prompt with system instructions and context.
func (b *PromptBuilder) Build(messages []Message, tools []ToolDefinition) (*PromptRequest, error) {
	system := b.systemPrompt

	// Append contextual information if available
	if b.context != nil {
		contextParts := make([]string, 0)

		if branch, err := b.context.GetGitBranch(); err == nil && branch != "" {
			contextParts = append(contextParts, fmt.Sprintf("Current git branch: %s", branch))
		}

		if status, err := b.context.GetGitStatus(); err == nil && status != "" {
			contextParts = append(contextParts, "Working directory status:\n"+status)
		}

		if info, err := b.context.GetWorkspaceInfo(); err == nil && info != "" {
			contextParts = append(contextParts, "Workspace context:\n"+info)
		}

		if len(contextParts) > 0 {
			system += "\n\n## Context\n" + strings.Join(contextParts, "\n")
		}
	}

	return &PromptRequest{
		System:    system,
		Messages:  messages,
		Tools:     tools,
		MaxTokens: b.maxTokens,
	}, nil
}

// BuildWithHistory constructs a prompt that includes conversation history with truncation.
func (b *PromptBuilder) BuildWithHistory(messages []Message, maxHistory int) (*PromptRequest, error) {
	// Truncate messages to fit within token budget
	truncated := b.truncateMessages(messages, maxHistory)

	return b.Build(truncated, nil)
}

// truncateMessages keeps the most recent messages that fit within limits.
func (b *PromptBuilder) truncateMessages(messages []Message, maxCount int) []Message {
	if len(messages) <= maxCount {
		return messages
	}

	// Keep system message + last N-1 messages
	result := make([]Message, 0, maxCount)
	systemIdx := -1
	for i, msg := range messages {
		if msg.Role == "system" {
			systemIdx = i
			break
		}
	}

	if systemIdx >= 0 {
		result = append(result, messages[systemIdx])
	}

	start := len(messages) - maxCount + len(result)
	if start < 0 {
		start = 0
	}

	for i := start; i < len(messages); i++ {
		result = append(result, messages[i])
	}

	return result
}

// PromptRequest is the complete request payload for an AI conversation.
type PromptRequest struct {
	System    string           `json:"system"`
	Messages  []Message        `json:"messages"`
	Tools     []ToolDefinition `json:"tools,omitempty"`
	MaxTokens int              `json:"max_tokens"`
}

// Message represents a single message in the conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// --- Context Providers ---

// FileContextProvider provides file-based context for prompts.
type FileContextProvider struct {
	rootDir string
}

// NewFileContextProvider creates a provider that reads workspace context from disk.
func NewFileContextProvider(rootDir string) *FileContextProvider {
	return &FileContextProvider{rootDir: rootDir}
}

// GetGitBranch returns the current git branch name.
func (p *FileContextProvider) GetGitBranch() (string, error) {
	// Implementation would call `git rev-parse --abbrev-ref HEAD`
	return "main", nil // placeholder
}

// GetGitStatus returns the git status output.
func (p *FileContextProvider) GetGitStatus() (string, error) {
	// Implementation would call `git status --porcelain`
	return "", nil // placeholder
}

// GetFileTree returns a simplified file tree for the workspace.
func (p *FileContextProvider) GetFileTree(root string) (string, error) {
	// Implementation would walk the directory tree
	return "", nil // placeholder
}

// GetRecentFiles returns recently modified files.
func (p *FileContextProvider) GetRecentFiles(limit int) ([]string, error) {
	// Implementation would use mtime-based sorting
	return []string{}, nil // placeholder
}

// GetWorkspaceInfo returns workspace metadata for context injection.
func (p *FileContextProvider) GetWorkspaceInfo() (string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Root directory: %s\n", p.rootDir))
	sb.WriteString(fmt.Sprintf("Scan time: %s\n", time.Now().Format(time.RFC3339)))
	return sb.String(), nil
}

// TemplateContextProvider provides templated context for prompts.
type TemplateContextProvider struct {
	templates map[string]string
	variables map[string]string
}

// NewTemplateContextProvider creates a provider with custom templates and variables.
func NewTemplateContextProvider() *TemplateContextProvider {
	return &TemplateContextProvider{
		templates: make(map[string]string),
		variables: make(map[string]string),
	}
}

// AddTemplate registers a named template string.
func (p *TemplateContextProvider) AddTemplate(name, tmpl string) {
	p.templates[name] = tmpl
}

// SetVariable sets a variable for template substitution.
func (p *TemplateContextProvider) SetVariable(key, value string) {
	p.variables[key] = value
}

// GetGitBranch returns the current git branch name.
func (p *TemplateContextProvider) GetGitBranch() (string, error) {
	if v, ok := p.variables["git_branch"]; ok {
		return v, nil
	}
	return "", nil
}

// GetGitStatus returns the git status output.
func (p *TemplateContextProvider) GetGitStatus() (string, error) {
	if v, ok := p.variables["git_status"]; ok {
		return v, nil
	}
	return "", nil
}

// GetFileTree returns a simplified file tree for the workspace.
func (p *TemplateContextProvider) GetFileTree(root string) (string, error) {
	if v, ok := p.templates["file_tree"]; ok {
		return v, nil
	}
	return "", nil
}

// GetRecentFiles returns recently modified files.
func (p *TemplateContextProvider) GetRecentFiles(limit int) ([]string, error) {
	if v, ok := p.variables["recent_files"]; ok {
		return strings.Split(v, "\n"), nil
	}
	return []string{}, nil
}

// GetWorkspaceInfo returns workspace metadata for context injection.
func (p *TemplateContextProvider) GetWorkspaceInfo() (string, error) {
	if v, ok := p.templates["workspace_info"]; ok {
		return v, nil
	}
	return "", nil
}

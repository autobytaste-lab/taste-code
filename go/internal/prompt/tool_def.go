// ToolDefinition represents a callable tool in the prompt sent to the LLM with name, description, and JSON Schema parameters — equivalent to the Rust ToolDefinition type.
package prompt

// ToolDefinition represents a tool that can be called during conversation.
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"`
}

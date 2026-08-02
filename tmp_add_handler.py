#!/usr/bin/env python3
"""Add handleFileServe handler to file_todo_handlers.go with proper Go formatting."""

# Read the existing file content
with open('go/internal/webui/file_todo_handlers.go', 'r') as f:
    content = f.read()

# Remove the last line (closing brace of shouldSkipFileTreeEntry) and trailing newlines
lines = content.split('\n')
while lines and lines[-1].strip() == '}':
    lines.pop()

# Reconstruct content without the last closing brace
content = '\n'.join(lines) + '\n'

# Build the complete new handler with proper Go formatting  
new_code_lines = [
    "",
    "// handleFileServe serves a file from the workspace with the correct MIME type for browser display.",
    "// Unlike /api/file/bytes (which forces a download) and /api/file (which returns JSON), this endpoint", 
    "// streams the raw file content so that browsers can render images, PDFs, and other media inline.", 
    "// Query params: path (required, relative or absolute), workspaceRoot (optional).", 
    "func (s *Server) handleFileServe(w http.ResponseWriter, r *http.Request) {", 
    "\tif r.Method != http.MethodGet {", 
    "\t\tmethodNotAllowed(w, http.MethodGet)", 
    "\t\treturn", 
    "\t}", 
]

new_code_body_lines = [
]

output_content = content + '\n' + '\n'.join(new_code_lines) + '\n' + '\n'.join(new_code_body_lines) + '\n'

with open('go/internal/webui/file_todo_handlers.go', 'w') as f:  
    f.write(output_content)  

print("Done adding handleFileServe handler opening")

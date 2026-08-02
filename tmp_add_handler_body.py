#!/usr/bin/env python3
"""Add the rest of handleFileServe handler body and detectMimeTypeForServe helper."""

# Read the existing file content
with open('go/internal/webui/file_todo_handlers.go', 'r') as f:
    content = f.read()

# Find where we need to insert the rest of the handler (after "return\n\t}")
marker = "\tmethodNotAllowed(w, http.MethodGet)\n\t\treturn\n\t}"
if marker not in content:
    print("ERROR: Could not find marker")
    exit(1)

idx = content.find(marker) + len(marker) + 1  # +1 for newline after marker

# Build the rest of the handler body with proper Go formatting  
rest_of_handler_lines = [
    "", 
    "\troot := s.requestWorkspaceRoot(r)", 
    "\tif root == \"\" {", 
    "\t\thttp.Error(w, \"workspace cwd is not configured\", http.StatusInternalServerError)", 
    "\t\treturn", 
    "\t}", 
]

rest_body_lines = [
]

output_content = content[:idx] + '\n' + '\n'.join(rest_of_handler_lines) + '\n' + '\n'.join(rest_body_lines) + '\n' + content[idx:]

with open('go/internal/webui/file_todo_handlers.go', 'w') as f:  
    f.write(output_content)  

print("Done adding handler body")

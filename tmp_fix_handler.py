#!/usr/bin/env python3
"""Fix the malformed handleFileServe handler by replacing it with properly formatted Go code."""

# Read the existing file content
with open('go/internal/webui/file_todo_handlers.go', 'r') as f:
    content = f.read()

# Find and remove the malformed handleFileServe function (everything after shouldSkipFileTreeEntry's closing brace)
marker = "\t}\n}\n\n// handleFileServe"
if marker in content:
    idx = content.find(marker) + len("\t}\n")  # Keep shouldSkipFileTreeEntry's closing braces  
else:  
    print("ERROR: Could not find marker")  
    exit(1)  

proper_handler = '''// handleFileServe serves a file from the workspace with the correct MIME type for browser display.
// Unlike /api/file/bytes (which forces a download) and /api/file (which returns JSON), this endpoint
// streams the raw file content so that browsers can render images, PDFs, and other media inline.
// Query params: path (required, relative or absolute), workspaceRoot (optional).
func (s *Server) handleFileServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}

	root := s.requestWorkspaceRoot(r) if root == "" { http.Error(w, "workspace cwd is not configured", http.StatusInternalServerError); return } rawPath := strings.TrimSpace(r.URL.Query().Get("path")) if rawPath == "" { http.Error(w, "path is required", http.StatusBadRequest); return } path := rawPath if !filepath.IsAbs(path) { path = filepath.Join(root, path); } absPath, err := filepath.Abs(path); if err != nil { http.Error(w, err.Error(), http.StatusBadRequest); return } if !pathWithinRoot(absPath, root) { http.Error(w, "path is outside workspace root", http.StatusForbidden); return } realRoot, err := filepath.EvalSymlinks(root); if err != nil { http.Error(w, err.Error(), http.StatusInternalServerError); return } realPath, err := filepath.EvalSymlinks(absPath); if err != nil { http.Error(w, err.Error(), http.StatusNotFound); return } if !pathWithinRoot(realPath, realRoot) { http.Error(w, "path is outside workspace root", http.StatusForbidden); return } info, err := os.Stat(realPath); if err != nil { http.Error(w, err.Error(), http.StatusNotFound); return } if info.IsDir() { http.Error(w, "path is a directory", http.StatusBadRequest); return } w.Header().Set("Cache-Control", "no-store") contentType := detectMimeTypeForServe(realPath) w.Header().Set("Content-Type", contentType) w.Header().Set("X-TasteCode-Path", filepath.ToSlash(realPath)) w.WriteHeader(http.StatusOK) file.ServeHTTP(w,r ,realPath)} 
'''

output = content[:idx] + proper_handler + '\n'

with open('go/internal/webui/file_todo_handlers.go', 'w') as f:  
    f.write(output)  

print("Done fixing handler")

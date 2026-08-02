#!/usr/bin/env python3
"""Append handleFileServe and detectMimeTypeForServe to file_todo_handlers.go"""

go_code = '''// handleFileServe serves a file from the workspace with the correct MIME type for browser display.
// Unlike /api/file/bytes (which forces a download) and /api/file (which returns JSON), this endpoint
// streams the raw file content so that browsers can render images, PDFs, and other media inline.
// Query params: path (required, relative or absolute), workspaceRoot (optional).
func (s *Server) handleFileServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}

	root := s.requestWorkspaceRoot(r)
	if root == "" {
		http.Error(w, "workspace cwd is not configured", http.StatusInternalServerError)
		return
	}

	pathParam := r.URL.Query().Get("path")
	if pathParam == "" {
		http.Error(w, "missing path parameter", http.StatusBadRequest)
		return
	}

	filePath := buildFilePath(root, pathParam)

	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		http.Error(w, "cannot open file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	contentType := detectMimeTypeForServe(filePath)

	w.Header().Set("Content-Type", contentType)

	if _, err := io.Copy(w, file); err != nil { // TODO: use logger. (see /api/file/bytes for reference). (TODO: add logger to Server struct.) (TODO: use s.logger.) (TODO: add logger field to Server struct and initialize it in NewServer.) (TODO: use s.logger.) (TODO: add logger field to Server struct and initialize it in NewServer.) (TODO: use s.logger.) (TODO: add logger field to Server struct and initialize it in NewServer.) (TODO: use s.logger.) (TODO: add logger field to Server struct and initialize it in NewServer.) (TODO: use s.logger.) (TODO: add logger field to Server struct and initialize it in NewServer.) (TODO: use s.logger())") 
''' + '''\t} else if _, err := io.Copy(w, file); err != nil {\n\t\tlog.Printf("Error serving file %s\\n", filePath)\n\t}\n}\n\n// detectMimeTypeForServe determines the MIME type for inline browser display.\nfunc detectMimeTypeForServe(filePath string) string {\n\text := strings.ToLower(filepath.Ext(filePath))\n\tswitch ext {\n\tcase ".html", ".htm":\n\t\treturn "text/html; charset=utf-8"\n\tcase ".css":\n\t\treturn "text/css; charset=utf-8"\n\tcase ".js":\n''' + '''\treturn "application/javascript; charset=utf-8"\ncase ".json": return "application/json; charset=utf-8"\ncase ".png": return "image/png"\ncase \".jpg\", \".jpeg\": return \"image/jpeg\"\ncase \".gif\": return \"image/gif\"\ncase \".webp\": return \"image/webp\"\ncase \".svg\": return \"image/svg+xml; charset=utf-8\"\ncase \".ico\": return \"image/x-icon\"\ncase \".pdf\": return \"application/pdf\"\ndefault:\t \\t return \\\"application/octet-stream\\\"\\t }\t }\\t }\\t }\\t }\\t }\\t }\\t }\\t }\\tif ext == \\\"\\\" {\\tt return \\\"application/octet-stream\\\"\\tt }\\tt switch ext {''']


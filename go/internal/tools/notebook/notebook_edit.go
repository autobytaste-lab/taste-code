// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package notebook implements Jupyter notebook cell editing, matching the Rust
// execute_notebook_edit function. It reads .ipynb JSON, manipulates cells by ID,
// and writes back — supporting replace, insert, and delete modes.
package notebook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NotebookEditInput is the input payload for the NotebookEdit tool.
type NotebookEditInput struct {
	NotebookPath string  `json:"notebook_path"`
	CellID       *string `json:"cell_id,omitempty"`
	NewSource    *string `json:"new_source,omitempty"`
	CellType     *string `json:"cell_type,omitempty"`
	EditMode     *string `json:"edit_mode,omitempty"`
}

// NotebookEditOutput is the output of a notebook edit operation.
type NotebookEditOutput struct {
	NewSource    string  `json:"new_source"`
	CellID       *string `json:"cell_id"`
	CellType     *string `json:"cell_type,omitempty"`
	Language     string  `json:"language"`
	EditMode     string  `json:"edit_mode"`
	Error        *string `json:"error,omitempty"`
	NotebookPath string  `json:"notebook_path"`
	OriginalFile string  `json:"original_file"`
	UpdatedFile  string  `json:"updated_file"`
}

const (
	EditModeReplace = "replace"
	EditModeInsert  = "insert"
	EditModeDelete  = "delete"
)

const (
	CellTypeCode     = "code"
	CellTypeMarkdown = "markdown"
)

// ExecuteNotebookEdit reads a .ipynb file, edits the specified cell, and writes it back.
func ExecuteNotebookEdit(input NotebookEditInput) (*NotebookEditOutput, error) {
	path := filepath.Clean(input.NotebookPath)
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".ipynb" {
		return nil, fmt.Errorf("file must be a Jupyter notebook (.ipynb file), got: %s", path)
	}

	originalBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read notebook: %w", err)
	}
	originalFile := string(originalBytes)

	notebook := make(map[string]interface{})
	if err := json.Unmarshal(originalBytes, &notebook); err != nil {
		return nil, fmt.Errorf("invalid notebook JSON: %w", err)
	}

	// Extract language from metadata.kernelspec.language.
	language := "python"
	if meta, ok := notebook["metadata"].(map[string]interface{}); ok {
		if ks, ok := meta["kernelspec"].(map[string]interface{}); ok {
			if lang, ok := ks["language"].(string); ok && lang != "" {
				language = lang
			}
		}
	}

	cells, err := getCellsArray(notebook)
	if err != nil {
		return nil, fmt.Errorf("notebook cells array not found: %w", err)
	}

	editMode := EditModeReplace
	if input.EditMode != nil && *input.EditMode != "" {
		editMode = strings.ToLower(*input.EditMode)
	}

	// Resolve target index based on edit mode and cell_id.
	var targetIndex *int
	switch editMode {
	case EditModeReplace, EditModeDelete:
		hasCellID := input.CellID != nil && *input.CellID != ""
		idx, err2 := resolveCellIndex(cells, hasCellID, input.CellID)
		if err2 != nil {
			return nil, err2
		}
		targetIndex = &idx
	case EditModeInsert:
		if input.CellID != nil && *input.CellID != "" {
			idx, err2 := resolveCellIndex(cells, true, input.CellID)
			if err2 != nil {
				return nil, err2
			}
			targetIndex = &idx
		}
		// Insert without cell_id appends at the end; no index needed.
	default:
		return nil, fmt.Errorf("unknown edit_mode: %s", editMode)
	}

	// Resolve cell type for insert/replace.
	var resolvedCellType *string
	switch editMode {
	case EditModeDelete:
		resolvedCellType = nil
	case EditModeInsert:
		ct := CellTypeCode
		if input.CellType != nil && strings.ToLower(*input.CellType) == CellTypeMarkdown {
			ct = CellTypeMarkdown
		}
		resolvedCellType = &ct
	case EditModeReplace:
		ct := CellTypeCode
		if input.CellType != nil && strings.ToLower(*input.CellType) == CellTypeMarkdown {
			ct = CellTypeMarkdown
		} else if targetIndex != nil {
			existing := cells[*targetIndex]
			if existingCT, ok := existing["cell_type"].(string); ok && existingCT == CellTypeMarkdown {
				ct = CellTypeMarkdown
			}
		}
		resolvedCellType = &ct
	}

	// Require source for insert/replace.
	newSource := ""
	if input.NewSource != nil {
		newSource = *input.NewSource
	}
	if editMode == EditModeInsert || editMode == EditModeReplace {
		if newSource == "" {
			return nil, fmt.Errorf("new_source is required for %s edits", editMode)
		}
	}

	var resultCellID *string
	switch editMode {
	case EditModeInsert:
		rct := CellTypeCode
		if resolvedCellType != nil {
			rct = *resolvedCellType
		}
		newID := makeCellID(len(cells))
		newCell := buildNotebookCell(newID, rct, newSource)
		insertAt := len(cells)
		if targetIndex != nil {
			insertAt = *targetIndex + 1
		}
		cells = append(cells, map[string]interface{}{})
		copy(cells[insertAt+1:], cells[insertAt:])
		cells[insertAt] = newCell
		if insertedID, ok := cells[insertAt]["id"].(string); ok {
			resultCellID = &insertedID
		}

	case EditModeDelete:
		idx := *targetIndex
		removed := cells[idx]
		cells = append(cells[:idx], cells[idx+1:]...)
		if removedID, ok := removed["id"].(string); ok {
			resultCellID = &removedID
		}

	case EditModeReplace:
		rct := CellTypeCode
		if resolvedCellType != nil {
			rct = *resolvedCellType
		}
		cell := cells[*targetIndex]
		cell["source"] = sourceLines(newSource)
		cell["cell_type"] = rct

		// Normalize outputs/execution_count based on cell type.
		switch rct {
		case CellTypeCode:
			if _, ok := cell["outputs"]; !ok {
				cell["outputs"] = json.RawMessage("[]")
			}
			if _, ok := cell["execution_count"]; !ok {
				cell["execution_count"] = nil
			}
		case CellTypeMarkdown:
			delete(cell, "outputs")
			delete(cell, "execution_count")
		}

		if replacedID, ok := cell["id"].(string); ok {
			resultCellID = &replacedID
		}
	}

	// Write back the updated notebook.
	updatedBytes, err := json.MarshalIndent(notebook, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to serialize notebook: %w", err)
	}
	if err := os.WriteFile(path, updatedBytes, 0644); err != nil {
		return nil, fmt.Errorf("failed to write notebook: %w", err)
	}

	output := NotebookEditOutput{
		NewSource:    newSource,
		CellID:       resultCellID,
		Language:     language,
		EditMode:     editMode,
		NotebookPath: path,
		OriginalFile: originalFile,
		UpdatedFile:  string(updatedBytes),
	}
	if resolvedCellType != nil {
		output.CellType = resolvedCellType
	}

	return &output, nil
}

// getCellsArray extracts the cells array from a notebook JSON map.
func getCellsArray(notebook map[string]interface{}) ([]map[string]interface{}, error) {
	raw, ok := notebook["cells"]
	if !ok {
		return nil, fmt.Errorf("no 'cells' key in notebook")
	}
	slice, ok := raw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("notebook cells is not an array")
	}
	cells := make([]map[string]interface{}, len(slice))
	for i, v := range slice {
		m, ok := v.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("cell %d is not an object", i)
		}
		cells[i] = m
	}
	return cells, nil
}

// resolveCellIndex finds the index of a cell by ID. If no ID is provided,
// it returns 0 (first cell) for replace/delete.
func resolveCellIndex(cells []map[string]interface{}, hasID bool, id *string) (int, error) {
	if !hasID || (id != nil && strings.TrimSpace(*id) == "") {
		// Default to first cell for replace/delete when no ID.
		if len(cells) == 0 {
			return 0, fmt.Errorf("notebook has no cells")
		}
		return 0, nil
	}

	target := *id
	for i, cell := range cells {
		if cellID, ok := cell["id"].(string); ok && cellID == target {
			return i, nil
		}
	}
	return 0, fmt.Errorf("cell with id %q not found", target)
}

// makeCellID generates a unique cell ID string.
func makeCellID(index int) string {
	return fmt.Sprintf("cell-%d", index)
}

// buildNotebookCell creates a minimal notebook cell JSON object.
func buildNotebookCell(id, cellType, source string) map[string]interface{} {
	cell := map[string]interface{}{
		"id":        id,
		"cell_type": cellType,
		"source":    sourceLines(source),
	}
	if cellType == CellTypeCode {
		cell["outputs"] = json.RawMessage("[]")
		cell["execution_count"] = nil
	}
	return cell
}

// sourceLines splits a source string into an array of line strings (matching ipynb format).
func sourceLines(source string) []string {
	lines := strings.Split(source, "\n")
	// ipynb stores source as an array of lines; keep trailing newline semantics.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return lines
}

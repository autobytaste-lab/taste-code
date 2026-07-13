// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDotEnvValue verifies the behavior covered by dot env value.
func TestDotEnvValue(t *testing.T) {
	t.Run("from environment variable", func(t *testing.T) {
		os.Setenv("DOTENV_TEST_KEY", "env-value")
		defer os.Unsetenv("DOTENV_TEST_KEY")

		val, err := DotEnvValue("DOTENV_TEST_KEY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "env-value" {
			t.Errorf("expected 'env-value', got '%s'", val)
		}
	})

	t.Run("from .env file", func(t *testing.T) {
		tmpDir := t.TempDir()
		envContent := `MY_KEY=my-env-file-value
OTHER_KEY=other-value`
		err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(envContent), 0644)
		if err != nil {
			t.Fatalf("failed to write .env: %v", err)
		}

		// Save and change CWD
		origWd, _ := os.Getwd()
		os.Chdir(tmpDir)
		defer os.Chdir(origWd)

		val, err := DotEnvValue("MY_KEY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "my-env-file-value" {
			t.Errorf("expected 'my-env-file-value', got '%s'", val)
		}

		// Non-existent key should return error
		_, err = DotEnvValue("NONEXISTENT_KEY")
		if err == nil {
			t.Fatal("expected error for non-existent key")
		}
	})

	t.Run("env var takes precedence over .env", func(t *testing.T) {
		tmpDir := t.TempDir()
		envContent := `MY_KEY=from-env-file`
		err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(envContent), 0644)
		if err != nil {
			t.Fatalf("failed to write .env: %v", err)
		}

		os.Setenv("MY_KEY", "from-env-var")
		defer os.Unsetenv("MY_KEY")

		origWd, _ := os.Getwd()
		os.Chdir(tmpDir)
		defer os.Chdir(origWd)

		val, err := DotEnvValue("MY_KEY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "from-env-var" {
			t.Errorf("expected 'from-env-var', got '%s'", val)
		}
	})

	t.Run("handles quoted values", func(t *testing.T) {
		tmpDir := t.TempDir()
		envContent := `QUOTED_KEY="quoted value with spaces"
SINGLE_QUOTED='single quoted'`
		err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(envContent), 0644)
		if err != nil {
			t.Fatalf("failed to write .env: %v", err)
		}

		origWd, _ := os.Getwd()
		os.Chdir(tmpDir)
		defer os.Chdir(origWd)

		val, err := DotEnvValue("QUOTED_KEY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "quoted value with spaces" {
			t.Errorf("expected 'quoted value with spaces', got '%s'", val)
		}

		val2, err := DotEnvValue("SINGLE_QUOTED")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val2 != "single quoted" {
			t.Errorf("expected 'single quoted', got '%s'", val2)
		}
	})

	t.Run("skips comments and empty lines", func(t *testing.T) {
		tmpDir := t.TempDir()
		envContent := `# This is a comment
KEY1=value1

  # Indented comment
KEY2=value2`
		err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(envContent), 0644)
		if err != nil {
			t.Fatalf("failed to write .env: %v", err)
		}

		origWd, _ := os.Getwd()
		os.Chdir(tmpDir)
		defer os.Chdir(origWd)

		val, err := DotEnvValue("KEY1")
		if err != nil || val != "value1" {
			t.Errorf("expected 'value1', got '%s' (err=%v)", val, err)
		}

		val2, err := DotEnvValue("KEY2")
		if err != nil || val2 != "value2" {
			t.Errorf("expected 'value2', got '%s' (err=%v)", val2, err)
		}
	})

	t.Run("walks up directory tree", func(t *testing.T) {
		tmpDir := t.TempDir()
		parentEnv := `PARENT_KEY=parent-value`
		err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(parentEnv), 0644)
		if err != nil {
			t.Fatalf("failed to write parent .env: %v", err)
		}

		childDir := filepath.Join(tmpDir, "subdir")
		err = os.MkdirAll(childDir, 0755)
		if err != nil {
			t.Fatalf("failed to create subdir: %v", err)
		}

		origWd, _ := os.Getwd()
		os.Chdir(childDir)
		defer os.Chdir(origWd)

		val, err := DotEnvValue("PARENT_KEY")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "parent-value" {
			t.Errorf("expected 'parent-value', got '%s'", val)
		}
	})

	t.Run("no .env file returns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		origWd, _ := os.Getwd()
		os.Chdir(tmpDir)
		defer os.Chdir(origWd)

		_, err := DotEnvValue("ANY_KEY")
		if err == nil {
			t.Fatal("expected error when no .env file exists")
		}
	})
}

// TestReadEnvFile verifies the behavior covered by read env file.
func TestReadEnvFile(t *testing.T) {
	tmpDir := t.TempDir()
	envContent := `KEY1=value1
KEY2="value with spaces"
# comment line
`
	err := os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(envContent), 0644)
	if err != nil {
		t.Fatalf("failed to write .env: %v", err)
	}

	val, ok := readEnvFile(filepath.Join(tmpDir, ".env"), "KEY1")
	if !ok || val != "value1" {
		t.Errorf("expected 'value1', got '%s' (ok=%v)", val, ok)
	}

	val2, ok2 := readEnvFile(filepath.Join(tmpDir, ".env"), "KEY2")
	if !ok2 || val2 != "value with spaces" {
		t.Errorf("expected 'value with spaces', got '%s' (ok=%v)", val2, ok2)
	}

	_, ok3 := readEnvFile(filepath.Join(tmpDir, ".env"), "NONEXISTENT")
	if ok3 {
		t.Error("expected false for non-existent key")
	}

	_, ok4 := readEnvFile(filepath.Join(tmpDir, "nonexistent.env"), "KEY1")
	if ok4 {
		t.Error("expected false for nonexistent file")
	}
}

// TestParseDotenv verifies the behavior covered by parse dotenv.
func TestParseDotenv(t *testing.T) {
	// Matching Rust test: parse_dotenv_extracts_keys_handles_comments_quotes_and_export_prefix
	body := `# this is a comment

ANTHROPIC_API_KEY=plain-value
XAI_API_KEY="quoted-value"
OPENAI_API_KEY='single-quoted'
export GROK_API_KEY=exported-value
   PADDED_KEY  =  padded-value  
EMPTY_VALUE=
NO_EQUALS_LINE
`

	values := ParseDotenv(body)

	if got := values["ANTHROPIC_API_KEY"]; got != "plain-value" {
		t.Errorf("ANTHROPIC_API_KEY: expected 'plain-value', got '%s'", got)
	}
	if got := values["XAI_API_KEY"]; got != "quoted-value" {
		t.Errorf("XAI_API_KEY: expected 'quoted-value', got '%s'", got)
	}
	if got := values["OPENAI_API_KEY"]; got != "single-quoted" {
		t.Errorf("OPENAI_API_KEY: expected 'single-quoted', got '%s'", got)
	}
	if got := values["GROK_API_KEY"]; got != "exported-value" {
		t.Errorf("GROK_API_KEY: expected 'exported-value', got '%s'", got)
	}
	if got := values["PADDED_KEY"]; got != "padded-value" {
		t.Errorf("PADDED_KEY: expected 'padded-value', got '%s'", got)
	}
	if got := values["EMPTY_VALUE"]; got != "" {
		t.Errorf("EMPTY_VALUE: expected '', got '%s'", got)
	}
	if _, ok := values["NO_EQUALS_LINE"]; ok {
		t.Error("NO_EQUALS_LINE should not be present")
	}
	if _, ok := values["# this is a comment"]; ok {
		t.Error("comment line should not be present")
	}
}

// TestLoadDotenvFile verifies the behavior covered by load dotenv file.
func TestLoadDotenvFile(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	err := os.WriteFile(envPath, []byte("ANTHROPIC_API_KEY=secret-from-file\n# comment\nXAI_API_KEY=\"xai-secret\"\n"), 0644)
	if err != nil {
		t.Fatalf("failed to write .env: %v", err)
	}

	// Load existing file
	loaded, err := LoadDotenvFile(envPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := loaded["ANTHROPIC_API_KEY"]; got != "secret-from-file" {
		t.Errorf("expected 'secret-from-file', got '%s'", got)
	}
	if got := loaded["XAI_API_KEY"]; got != "xai-secret" {
		t.Errorf("expected 'xai-secret', got '%s'", got)
	}

	// Missing file returns error
	_, err = LoadDotenvFile(filepath.Join(tmpDir, "does-not-exist.env"))
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

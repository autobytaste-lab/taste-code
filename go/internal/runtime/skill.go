// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SkillInput/SkillOutput with ResolveSkillPath: compatibility wrappers around
// the shared skills manager used by the runtime skill tool and command UI.
package runtime

import (
	"fmt"

	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

// SkillInput represents the input for the Skill tool.
type SkillInput struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

// SkillOutput represents the output of loading a skill definition.
type SkillOutput struct {
	Skill       string  `json:"skill"`
	Path        string  `json:"path"`
	Args        *string `json:"args,omitempty"`
	Description *string `json:"description,omitempty"`
	Prompt      string  `json:"prompt"`
}

// ExecuteSkill loads a skill definition from the filesystem and returns its content.
func ExecuteSkill(input SkillInput) (SkillOutput, error) {
	loaded, err := skillspkg.NewManager("").Load(skillspkg.LoadInput{Skill: input.Skill, Args: input.Args})
	if err != nil {
		return SkillOutput{}, fmt.Errorf("skill resolution failed: %w", err)
	}
	output := SkillOutput{
		Skill:  loaded.Skill,
		Path:   loaded.Path,
		Prompt: loaded.Prompt,
	}
	if loaded.Args != "" {
		output.Args = &loaded.Args
	}
	if loaded.Description != "" {
		output.Description = &loaded.Description
	}
	return output, nil
}

// ResolveSkillPath finds the skill file by searching project-local and global lookup roots.
func ResolveSkillPath(skill string) (string, error) {
	info, err := skillspkg.NewManager("").Resolve(skill)
	if err != nil {
		return "", fmt.Errorf("skill resolution failed: %w", err)
	}
	return info.Path, nil
}

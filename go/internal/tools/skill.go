// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SkillInput/SkillOutput with ExecuteSkill loads project and user skill
// definitions through the shared skills manager.
package tools

import (
	"fmt"

	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

// SkillInput represents the input to a skill load operation.
type SkillInput struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

// SkillOutput represents the result of loading a skill definition.
type SkillOutput struct {
	Skill       string `json:"skill"`
	Path        string `json:"path"`
	Args        string `json:"args,omitempty"`
	Description string `json:"description,omitempty"`
	Prompt      string `json:"prompt"`
}

// ExecuteSkill loads a skill definition and returns structured skill output.
func ExecuteSkill(input SkillInput) (SkillOutput, error) {
	loaded, err := skillspkg.NewManager("").Load(skillspkg.LoadInput{Skill: input.Skill, Args: input.Args})
	if err != nil {
		return SkillOutput{}, err
	}

	return SkillOutput{
		Skill:       loaded.Skill,
		Path:        loaded.Path,
		Args:        loaded.Args,
		Description: loaded.Description,
		Prompt:      loaded.Prompt,
	}, nil
}

// ResolveSkillPath exposes the shared skill resolver for callers that only need
// the resolved markdown file.
func ResolveSkillPath(skill string) (string, error) {
	info, err := skillspkg.NewManager("").Resolve(skill)
	if err != nil {
		return "", fmt.Errorf("skill resolution failed: %w", err)
	}
	return info.Path, nil
}

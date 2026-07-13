// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

// runSkillsCommand implements the run skills command operation.
func runSkillsCommand(args string, format cli.OutputFormat) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	output, err := skillspkg.ExecuteCommand(args, cwd)
	if err != nil {
		return err
	}
	if format == cli.OutputJSON {
		rendered, err := skillspkg.RenderJSON(output)
		if err != nil {
			return err
		}
		fmt.Println(rendered)
		return nil
	}
	fmt.Println(skillspkg.RenderText(output))
	return nil
}

// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package modelrouting

import "strings"

// NormalizeResponsibility normalizes responsibility.
func NormalizeResponsibility(value string) AgentResponsibility {
	key := strings.ToLower(strings.TrimSpace(value))
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")
	switch key {
	case "research", "researcher", "explore", "explorer", "domain_researcher", "project_researcher", "codebase_mapper",
		"gsd_phase_researcher", "gsd_project_researcher", "gsd_codebase_mapper", "gsd_ui_researcher", "gsd_intel_updater", "gsd_advisor_researcher":
		return ResponsibilityResearch
	case "business", "business_analysis", "business_analyst", "user_profiler", "assumptions_analyzer",
		"gsd_business_analyst", "gsd_user_profiler", "gsd_assumptions_analyzer":
		return ResponsibilityBusinessAnalysis
	case "plan", "planner", "planning", "roadmap", "roadmapper", "spec", "specification",
		"gsd_planner", "gsd_roadmapper":
		return ResponsibilityPlan
	case "architecture", "architect", "software_architect", "software_achitecture", "system_engineer", "framework_selector", "design",
		"gsd_architect", "gsd_software_architect", "gsd_system_engineer", "gsd_framework_selector":
		return ResponsibilityArchitecture
	case "implement", "implementation", "executor", "execute", "developer", "builder", "fixer", "code_fixer", "worker",
		"gsd_executor", "gsd_implementer", "gsd_fixer", "gsd_code_fixer", "gsd_ui_implementer":
		return ResponsibilityImplement
	case "qa", "verify", "verifier", "validation", "tester", "test", "integration_checker",
		"gsd_qa", "gsd_qa_engineer", "gsd_verifier", "gsd_plan_checker", "gsd_integration_checker", "gsd_doc_verifier", "gsd_ui_checker":
		return ResponsibilityQA
	case "review", "reviewer", "audit", "auditor", "security", "security_auditor", "code_review",
		"gsd_reviewer", "gsd_code_reviewer", "gsd_security_auditor", "gsd_ui_auditor", "gsd_nyquist_auditor", "gsd_eval_auditor":
		return ResponsibilityReview
	case "debug", "debugger", "root_cause", "debug_session_manager", "gsd_debugger", "gsd_debug_session_manager":
		return ResponsibilityDebug
	case "summary", "summarize", "synthesizer", "compact", "handoff", "research_synthesizer", "gsd_research_synthesizer":
		return ResponsibilitySummary
	case "docs", "doc", "documentation", "doc_writer", "docs_update", "gsd_doc_writer":
		return ResponsibilityDocs
	case "classification", "classifier", "classify", "intent":
		return ResponsibilityClassification
	case "multimodal", "vision", "image", "video", "audio":
		return ResponsibilityMultimodal
	default:
		return ""
	}
}

// ClassifyResponsibility implements the classify responsibility operation.
func ClassifyResponsibility(input ResponsibilityInput) AgentResponsibility {
	if responsibility := NormalizeResponsibility(input.Responsibility); responsibility != "" {
		return responsibility
	}
	text := strings.ToLower(strings.Join([]string{input.SubagentType, input.LaneName, input.Description, input.Prompt}, " "))
	switch {
	case containsAny(text, "business", "market", "persona", "user profiler"):
		return ResponsibilityBusinessAnalysis
	case containsAny(text, "architect", "architecture", "system engineer", "framework", "tech stack", "design system"):
		return ResponsibilityArchitecture
	case containsAny(text, "plan", "roadmap", "spec", "milestone"):
		return ResponsibilityPlan
	case containsAny(text, "review", "auditor", "audit", "security"):
		return ResponsibilityReview
	case containsAny(text, "verify", "qa", "test", "validation"):
		return ResponsibilityQA
	case containsAny(text, "debug", "root cause", "reproduce", "diagnose"):
		return ResponsibilityDebug
	case containsAny(text, "summarize", "summary", "synthesizer", "compact", "handoff"):
		return ResponsibilitySummary
	case containsAny(text, "docs", "documentation", "readme", "changelog"):
		return ResponsibilityDocs
	case containsAny(text, "classify", "classification", "intent"):
		return ResponsibilityClassification
	case containsAny(text, "research", "explore", "map codebase", "domain"):
		return ResponsibilityResearch
	case containsAny(text, "image", "vision", "video", "audio", "screenshot"):
		return ResponsibilityMultimodal
	case input.ToolUsing:
		return ResponsibilityImplement
	default:
		return ResponsibilitySummary
	}
}

// containsAny implements the contains any operation.
func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

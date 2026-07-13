// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"strings"
	"testing"
)

// TestPreviewPolicyFindsMissingTagsAndUnexpectedDeviceTags verifies the behavior covered by
// preview policy finds missing tags and unexpected device tags.
func TestPreviewPolicyFindsMissingTagsAndUnexpectedDeviceTags(t *testing.T) {
	preview := PreviewPolicy(
		&RawPolicyView{
			ETag: "etag-1",
			HuJSON: `{
				// Tailscale policy files may include comments and trailing commas.
				"tagOwners": {
					"tag:other": ["group:ops"],
					"tag:tastecode-runtime": ["autogroup:admin"],
				},
			}`,
		},
		[]DeviceView{
			{
				ID:       "device-1",
				NodeID:   "node-1",
				Hostname: "tastecode-dev",
				Tags:     []string{"tag:tastecode-runtime", "tag:other"},
			},
			{
				ID:       "device-2",
				Hostname: "unrelated",
				Tags:     []string{"tag:other"},
			},
		},
		[]string{"tag:tastecode-runtime", "tag:tastecode-admin"},
	)

	if preview.PolicyParseError != "" {
		t.Fatalf("PolicyParseError = %q", preview.PolicyParseError)
	}
	assertStringSlice(t, preview.RequiredTags, []string{"tag:tastecode-runtime", "tag:tastecode-admin"})
	assertStringSlice(t, preview.DeclaredTags, []string{"tag:other", "tag:tastecode-runtime"})
	assertStringSlice(t, preview.MissingTags, []string{"tag:tastecode-admin"})
	if len(preview.TagOwnershipChecks) != 2 {
		t.Fatalf("TagOwnershipChecks len = %d, want 2: %+v", len(preview.TagOwnershipChecks), preview.TagOwnershipChecks)
	}
	if preview.TagOwnershipChecks[0].Status != "exact_match_required" || !preview.TagOwnershipChecks[0].ExactMatchRequired {
		t.Fatalf("runtime tag ownership = %+v, want exact match required", preview.TagOwnershipChecks[0])
	}
	if preview.TagOwnershipChecks[1].Status != "missing_tag" {
		t.Fatalf("admin tag ownership = %+v, want missing tag", preview.TagOwnershipChecks[1])
	}
	if preview.ProposedPatch == nil || !preview.ProposedPatch.HasChanges {
		t.Fatalf("ProposedPatch = %+v, want changes", preview.ProposedPatch)
	}
	assertStringSlice(t, preview.ProposedPatch.TagOwnerUpdates[0].Owners, []string{"tag:tastecode-admin"})
	if !strings.Contains(preview.ProposedPatch.HuJSONSnippet, `"tag:tastecode-admin"`) {
		t.Fatalf("HuJSONSnippet missing proposed tag owner: %s", preview.ProposedPatch.HuJSONSnippet)
	}
	if len(preview.DevicesWithUnexpectedTags) != 1 {
		t.Fatalf("DevicesWithUnexpectedTags len = %d, want 1: %+v", len(preview.DevicesWithUnexpectedTags), preview.DevicesWithUnexpectedTags)
	}
	device := preview.DevicesWithUnexpectedTags[0]
	if device.ID != "device-1" || device.Hostname != "tastecode-dev" {
		t.Fatalf("unexpected device preview: %+v", device)
	}
	assertStringSlice(t, device.UnexpectedTags, []string{"tag:other"})
}

// TestPreviewPolicyChecksGroupsAndAccessRules verifies the behavior covered by preview policy
// checks groups and access rules.
func TestPreviewPolicyChecksGroupsAndAccessRules(t *testing.T) {
	preview := PreviewPolicyWithOptions(
		&RawPolicyView{
			ETag: "etag-2",
			HuJSON: `{
				"groups": {
					"group:tastecode-admins": ["dev@example.com"],
					"group:ops": ["ops@example.com"],
				},
				"tagOwners": {
					"tag:tastecode-runtime": ["group:tastecode-admins"],
					"tag:tastecode-admin": ["group:missing-admins"],
				},
				"acls": [
					{"action": "accept", "src": ["group:tastecode-admins"], "dst": ["tag:tastecode-runtime:8765"]}
				],
				"grants": [
					{"src": ["group:ops"], "dst": ["tag:tastecode-admin"], "ip": ["tcp:8765"]}
				],
			}`,
		},
		nil,
		PolicyPreviewOptions{
			RequiredTags: []string{"tag:tastecode-runtime", "tag:tastecode-admin"},
			AccessRequirements: []PolicyAccessRequirement{
				{Name: "runtime_api", DestinationTag: "tag:tastecode-runtime", Port: 8765},
				{Name: "admin_api", DestinationTag: "tag:tastecode-admin", Port: 8765},
				{Name: "monitor", DestinationTag: "tag:tastecode-runtime", Port: 9999},
			},
		},
	)

	if preview.PolicyParseError != "" {
		t.Fatalf("PolicyParseError = %q", preview.PolicyParseError)
	}
	assertStringSlice(t, preview.DeclaredGroups, []string{"group:ops", "group:tastecode-admins"})
	assertStringSlice(t, preview.MissingReferencedGroups, []string{"group:missing-admins"})
	if len(preview.AccessChecks) != 3 {
		t.Fatalf("AccessChecks len = %d, want 3: %+v", len(preview.AccessChecks), preview.AccessChecks)
	}
	if !preview.AccessChecks[0].Allowed || preview.AccessChecks[0].MatchedBy != "acl" {
		t.Fatalf("runtime access check = %+v, want allowed by ACL", preview.AccessChecks[0])
	}
	assertStringSlice(t, preview.AccessChecks[0].MatchedSources, []string{"group:tastecode-admins"})
	if !preview.AccessChecks[1].Allowed || preview.AccessChecks[1].MatchedBy != "grant" {
		t.Fatalf("admin access check = %+v, want allowed by grant", preview.AccessChecks[1])
	}
	if preview.AccessChecks[2].Allowed {
		t.Fatalf("monitor access check = %+v, want missing", preview.AccessChecks[2])
	}
	if preview.ProposedPatch == nil {
		t.Fatal("ProposedPatch is nil, want patch proposal")
	}
	assertStringSlice(t, preview.ProposedPatch.MissingGroups, []string{"group:missing-admins"})
	if len(preview.ProposedPatch.AccessRules) != 1 {
		t.Fatalf("AccessRules len = %d, want 1: %+v", len(preview.ProposedPatch.AccessRules), preview.ProposedPatch.AccessRules)
	}
	assertStringSlice(t, preview.ProposedPatch.AccessRules[0].Source, []string{"group:tastecode-admins"})
	assertStringSlice(t, preview.ProposedPatch.AccessRules[0].Destination, []string{"tag:tastecode-runtime:9999"})
	if !strings.Contains(preview.ProposedPatch.HuJSONSnippet, `"dst": [`) {
		t.Fatalf("HuJSONSnippet missing proposed ACL: %s", preview.ProposedPatch.HuJSONSnippet)
	}
}

// TestPreviewPolicyChecksOAuthTagOwnership verifies the behavior covered by preview policy
// checks o auth tag ownership.
func TestPreviewPolicyChecksOAuthTagOwnership(t *testing.T) {
	preview := PreviewPolicyWithOptions(
		&RawPolicyView{
			ETag: "etag-3",
			HuJSON: `{
				"tagOwners": {
					"tag:tastecode-runtime": ["tag:tastecode-runtime"],
					"tag:tastecode-worker": ["tag:tastecode-runtime"],
					"tag:tastecode-admin": ["group:tastecode-admins"],
				},
			}`,
		},
		nil,
		PolicyPreviewOptions{
			RequiredTags: []string{
				"tag:tastecode-runtime",
				"tag:tastecode-worker",
				"tag:tastecode-admin",
			},
		},
	)

	if preview.PolicyParseError != "" {
		t.Fatalf("PolicyParseError = %q", preview.PolicyParseError)
	}
	if len(preview.TagOwnershipChecks) != 3 {
		t.Fatalf("TagOwnershipChecks len = %d, want 3: %+v", len(preview.TagOwnershipChecks), preview.TagOwnershipChecks)
	}
	runtimeCheck := preview.TagOwnershipChecks[0]
	if !runtimeCheck.ExplicitlyAssignable || !runtimeCheck.SelfOwned || runtimeCheck.Status != "self_owned" {
		t.Fatalf("runtime tag ownership = %+v, want self-owned", runtimeCheck)
	}
	workerCheck := preview.TagOwnershipChecks[1]
	if !workerCheck.ExplicitlyAssignable || !workerCheck.OwnedByConfiguredTag || workerCheck.Status != "owned_by_configured_tag" {
		t.Fatalf("worker tag ownership = %+v, want owned by configured tag", workerCheck)
	}
	adminCheck := preview.TagOwnershipChecks[2]
	if adminCheck.ExplicitlyAssignable || !adminCheck.ExactMatchRequired || adminCheck.Status != "exact_match_required" {
		t.Fatalf("admin tag ownership = %+v, want exact match required", adminCheck)
	}
	if preview.ProposedPatch == nil {
		t.Fatal("ProposedPatch is nil, want exact-match owner update proposal")
	}
	if len(preview.ProposedPatch.TagOwnerUpdates) != 1 {
		t.Fatalf("TagOwnerUpdates len = %d, want 1: %+v", len(preview.ProposedPatch.TagOwnerUpdates), preview.ProposedPatch.TagOwnerUpdates)
	}
	if preview.ProposedPatch.TagOwnerUpdates[0].Tag != "tag:tastecode-admin" {
		t.Fatalf("TagOwnerUpdates[0] = %+v, want tag:tastecode-admin", preview.ProposedPatch.TagOwnerUpdates[0])
	}
	assertStringSlice(t, preview.ProposedPatch.TagOwnerUpdates[0].Owners, []string{"group:tastecode-admins", "tag:tastecode-admin"})
}

// TestPreviewPolicyMapsRuntimeLabelsOnlyWhenTagIsAssignable verifies the behavior covered by
// preview policy maps runtime labels only when tag is assignable.
func TestPreviewPolicyMapsRuntimeLabelsOnlyWhenTagIsAssignable(t *testing.T) {
	preview := PreviewPolicyWithOptions(
		&RawPolicyView{
			ETag: "etag-labels",
			HuJSON: `{
				"tagOwners": {
					"tag:tastecode-runtime": ["tag:tastecode-runtime"],
					"tag:tastecode-team-ops": ["tag:tastecode-runtime"],
					"tag:tastecode-project-api": ["group:tastecode-admins"],
				},
			}`,
		},
		nil,
		PolicyPreviewOptions{
			RequiredTags: []string{"tag:tastecode-runtime"},
			RuntimeLabels: map[string]string{
				"team":    "Ops",
				"project": "API",
				"lane":    "Workers",
			},
		},
	)

	if preview.PolicyParseError != "" {
		t.Fatalf("PolicyParseError = %q", preview.PolicyParseError)
	}
	if len(preview.LabelTagMappings) != 3 {
		t.Fatalf("LabelTagMappings len = %d, want 3: %+v", len(preview.LabelTagMappings), preview.LabelTagMappings)
	}
	assertLabelMapping := func(index int, tag string, status string, assignable bool) {
		t.Helper()
		got := preview.LabelTagMappings[index]
		if got.Tag != tag || got.Status != status || got.Assignable != assignable {
			t.Fatalf("mapping[%d] = %+v, want tag=%s status=%s assignable=%v", index, got, tag, status, assignable)
		}
	}
	assertLabelMapping(0, "tag:tastecode-lane-workers", "missing_policy_tag", false)
	assertLabelMapping(1, "tag:tastecode-project-api", "not_assignable", false)
	assertLabelMapping(2, "tag:tastecode-team-ops", "assignable", true)
}

// TestPreviewPolicyReportsPolicyParseError verifies the behavior covered by preview policy
// reports policy parse error.
func TestPreviewPolicyReportsPolicyParseError(t *testing.T) {
	preview := PreviewPolicy(
		&RawPolicyView{ETag: "etag-bad", HuJSON: `{"tagOwners":`},
		nil,
		[]string{"tag:tastecode-runtime"},
	)

	if !strings.Contains(preview.PolicyParseError, "parse policy HuJSON") {
		t.Fatalf("PolicyParseError = %q", preview.PolicyParseError)
	}
	assertStringSlice(t, preview.RequiredTags, []string{"tag:tastecode-runtime"})
	if len(preview.MissingTags) != 0 {
		t.Fatalf("MissingTags = %v, want empty when parsing fails", preview.MissingTags)
	}
}

// assertStringSlice implements the assert string slice operation.
func assertStringSlice(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("slice length = %d, want %d: got=%v want=%v", len(got), len(want), got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("slice[%d] = %q, want %q: got=%v want=%v", i, got[i], want[i], got, want)
		}
	}
}

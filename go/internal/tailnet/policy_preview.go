// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/tailscale/hujson"
)

type PolicyPreview struct {
	RequiredTags              []string                  `json:"requiredTags"`
	DeclaredTags              []string                  `json:"declaredTags"`
	MissingTags               []string                  `json:"missingTags"`
	TagOwnershipChecks        []PolicyTagOwnershipCheck `json:"tagOwnershipChecks,omitempty"`
	DeclaredGroups            []string                  `json:"declaredGroups,omitempty"`
	MissingReferencedGroups   []string                  `json:"missingReferencedGroups,omitempty"`
	AccessChecks              []PolicyAccessCheck       `json:"accessChecks,omitempty"`
	LabelTagMappings          []PolicyLabelTagMapping   `json:"labelTagMappings,omitempty"`
	ProposedPatch             *PolicyPatchProposal      `json:"proposedPatch,omitempty"`
	DevicesWithUnexpectedTags []DeviceTagPreview        `json:"devicesWithUnexpectedTags,omitempty"`
	PolicyETag                string                    `json:"policyETag,omitempty"`
	PolicyParseError          string                    `json:"policyParseError,omitempty"`
}

type PolicyPreviewOptions struct {
	RequiredTags       []string
	AccessRequirements []PolicyAccessRequirement
	AdminGroup         string
	RuntimeLabels      map[string]string
}

type PolicyAccessRequirement struct {
	Name           string `json:"name"`
	DestinationTag string `json:"destinationTag"`
	Port           int    `json:"port,omitempty"`
}

type PolicyAccessCheck struct {
	Name           string   `json:"name"`
	DestinationTag string   `json:"destinationTag"`
	Port           int      `json:"port,omitempty"`
	Allowed        bool     `json:"allowed"`
	MatchedBy      string   `json:"matchedBy,omitempty"`
	MatchedSources []string `json:"matchedSources,omitempty"`
}

type PolicyTagOwnershipCheck struct {
	Tag                  string   `json:"tag"`
	Owners               []string `json:"owners,omitempty"`
	Declared             bool     `json:"declared"`
	ExplicitlyAssignable bool     `json:"explicitlyAssignable"`
	SelfOwned            bool     `json:"selfOwned"`
	OwnedByConfiguredTag bool     `json:"ownedByConfiguredTag"`
	ExactMatchRequired   bool     `json:"exactMatchRequired"`
	Status               string   `json:"status"`
}

type PolicyLabelTagMapping struct {
	LabelKey    string `json:"labelKey"`
	LabelValue  string `json:"labelValue"`
	Tag         string `json:"tag"`
	Declared    bool   `json:"declared"`
	Assignable  bool   `json:"assignable"`
	Status      string `json:"status"`
	Description string `json:"description,omitempty"`
}

type PolicyPatchProposal struct {
	HasChanges      bool                     `json:"hasChanges"`
	TagOwnerUpdates []PolicyTagOwnerProposal `json:"tagOwnerUpdates,omitempty"`
	MissingGroups   []string                 `json:"missingGroups,omitempty"`
	AccessRules     []PolicyACLProposal      `json:"accessRules,omitempty"`
	HuJSONSnippet   string                   `json:"hujsonSnippet,omitempty"`
	Notes           []string                 `json:"notes,omitempty"`
}

type PolicyTagOwnerProposal struct {
	Tag    string   `json:"tag"`
	Owners []string `json:"owners"`
}

type PolicyACLProposal struct {
	Action      string   `json:"action"`
	Source      []string `json:"src"`
	Destination []string `json:"dst"`
}

type DeviceTagPreview struct {
	ID             string   `json:"id"`
	NodeID         string   `json:"nodeId,omitempty"`
	Name           string   `json:"name,omitempty"`
	Hostname       string   `json:"hostname"`
	Tags           []string `json:"tags"`
	UnexpectedTags []string `json:"unexpectedTags"`
}

type policyPreviewDocument struct {
	Groups    map[string]json.RawMessage `json:"groups"`
	TagOwners map[string][]string        `json:"tagOwners"`
	ACLs      []policyPreviewACL         `json:"acls"`
	Grants    []policyPreviewGrant       `json:"grants"`
}

type policyPreviewACL struct {
	Action      string   `json:"action"`
	Source      []string `json:"src"`
	Destination []string `json:"dst"`
	Ports       []string `json:"ports"`
}

type policyPreviewGrant struct {
	Source      []string `json:"src"`
	Destination []string `json:"dst"`
	IP          []string `json:"ip"`
}

const defaultPolicyAdminGroup = "group:tastecode-admins"

// PreviewPolicy implements the preview policy operation.
func PreviewPolicy(raw *RawPolicyView, devices []DeviceView, requiredTags []string) PolicyPreview {
	return PreviewPolicyWithOptions(raw, devices, PolicyPreviewOptions{RequiredTags: requiredTags})
}

// DefaultPolicyPreviewOptions implements the default policy preview options operation.
func DefaultPolicyPreviewOptions(requiredTags []string, listenPort int, serveRuntimeAPI bool, serveMonitor bool) PolicyPreviewOptions {
	tags := cleanUniqueTags(requiredTags)
	requirements := make([]PolicyAccessRequirement, 0, len(tags)*2)
	for _, tag := range tags {
		if serveRuntimeAPI {
			requirements = append(requirements, PolicyAccessRequirement{
				Name:           "runtime_api",
				DestinationTag: tag,
				Port:           listenPort,
			})
		}
		if serveMonitor {
			requirements = append(requirements, PolicyAccessRequirement{
				Name:           "monitor",
				DestinationTag: tag,
				Port:           listenPort,
			})
		}
	}
	return PolicyPreviewOptions{
		RequiredTags:       tags,
		AccessRequirements: requirements,
		AdminGroup:         defaultPolicyAdminGroup,
	}
}

// PreviewPolicyWithOptions implements the preview policy with options operation.
func PreviewPolicyWithOptions(raw *RawPolicyView, devices []DeviceView, options PolicyPreviewOptions) PolicyPreview {
	required := cleanUniqueTags(options.RequiredTags)
	preview := PolicyPreview{RequiredTags: required}
	if raw != nil {
		preview.PolicyETag = strings.TrimSpace(raw.ETag)
		doc, err := parsePolicyPreviewDocument(raw.HuJSON)
		if err != nil {
			preview.PolicyParseError = err.Error()
		} else {
			preview.DeclaredTags = declaredPolicyTags(doc)
			preview.MissingTags = missingTags(required, preview.DeclaredTags)
			preview.TagOwnershipChecks = policyTagOwnershipChecks(doc, required)
			preview.DeclaredGroups = declaredPolicyGroups(doc)
			preview.MissingReferencedGroups = missingReferencedPolicyGroups(doc)
			preview.AccessChecks = policyAccessChecks(doc, options.AccessRequirements)
			preview.LabelTagMappings = policyLabelTagMappings(doc, options.RuntimeLabels, required)
			preview.ProposedPatch = policyPatchProposal(preview, options)
		}
	} else if len(required) > 0 {
		preview.PolicyParseError = "policy is not available"
	}
	preview.DevicesWithUnexpectedTags = devicesWithUnexpectedTags(devices, required)
	return preview
}

// parsePolicyPreviewDocument implements the parse policy preview document operation.
func parsePolicyPreviewDocument(text string) (policyPreviewDocument, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return policyPreviewDocument{}, nil
	}
	standard, err := hujson.Standardize([]byte(text))
	if err != nil {
		return policyPreviewDocument{}, fmt.Errorf("parse policy HuJSON: %w", err)
	}
	var doc policyPreviewDocument
	if err := json.Unmarshal(standard, &doc); err != nil {
		return policyPreviewDocument{}, fmt.Errorf("parse policy JSON: %w", err)
	}
	return doc, nil
}

// declaredPolicyTags implements the declared policy tags operation.
func declaredPolicyTags(doc policyPreviewDocument) []string {
	tags := make([]string, 0, len(doc.TagOwners))
	for tag := range doc.TagOwners {
		tags = append(tags, tag)
	}
	return sortedUniqueTags(tags)
}

// declaredPolicyGroups implements the declared policy groups operation.
func declaredPolicyGroups(doc policyPreviewDocument) []string {
	groups := make([]string, 0, len(doc.Groups))
	for group := range doc.Groups {
		groups = append(groups, group)
	}
	return sortedUniqueTags(groups)
}

// policyTagOwnershipChecks implements the policy tag ownership checks operation.
func policyTagOwnershipChecks(doc policyPreviewDocument, requiredTags []string) []PolicyTagOwnershipCheck {
	requiredTags = cleanUniqueTags(requiredTags)
	configured := make(map[string]bool, len(requiredTags))
	for _, tag := range requiredTags {
		configured[tag] = true
	}
	checks := make([]PolicyTagOwnershipCheck, 0, len(requiredTags))
	for _, tag := range requiredTags {
		owners, declared := doc.TagOwners[tag]
		owners = cleanUniqueTags(owners)
		check := PolicyTagOwnershipCheck{
			Tag:      tag,
			Owners:   owners,
			Declared: declared,
		}
		if !declared {
			check.Status = "missing_tag"
			checks = append(checks, check)
			continue
		}
		for _, owner := range owners {
			if owner == tag {
				check.SelfOwned = true
			}
			if configured[owner] {
				check.OwnedByConfiguredTag = true
			}
		}
		check.ExplicitlyAssignable = check.SelfOwned || check.OwnedByConfiguredTag
		if check.SelfOwned {
			check.Status = "self_owned"
		} else if check.OwnedByConfiguredTag {
			check.Status = "owned_by_configured_tag"
		} else {
			check.ExactMatchRequired = true
			check.Status = "exact_match_required"
		}
		checks = append(checks, check)
	}
	return checks
}

// policyLabelTagMappings implements the policy label tag mappings operation.
func policyLabelTagMappings(doc policyPreviewDocument, labels map[string]string, configuredTags []string) []PolicyLabelTagMapping {
	if len(labels) == 0 {
		return nil
	}
	configured := make(map[string]bool, len(configuredTags))
	for _, tag := range cleanUniqueTags(configuredTags) {
		configured[tag] = true
	}
	mappings := make([]PolicyLabelTagMapping, 0, len(labels))
	for key, value := range labels {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		tag := labelTagName(key, value)
		if tag == "" {
			continue
		}
		owners, declared := doc.TagOwners[tag]
		owners = cleanUniqueTags(owners)
		assignable := false
		for _, owner := range owners {
			if owner == tag || configured[owner] {
				assignable = true
				break
			}
		}
		status := "not_assignable"
		description := "Policy declares the label tag, but the configured runtime tags do not own it."
		if !declared {
			status = "missing_policy_tag"
			description = "Policy does not declare this optional label tag."
		} else if assignable {
			status = "assignable"
			description = "Policy permits this TasteCode label to be mirrored as a Tailscale tag."
		}
		mappings = append(mappings, PolicyLabelTagMapping{
			LabelKey:    key,
			LabelValue:  value,
			Tag:         tag,
			Declared:    declared,
			Assignable:  declared && assignable,
			Status:      status,
			Description: description,
		})
	}
	sort.Slice(mappings, func(i, j int) bool {
		if mappings[i].Tag == mappings[j].Tag {
			return mappings[i].LabelKey < mappings[j].LabelKey
		}
		return mappings[i].Tag < mappings[j].Tag
	})
	return mappings
}

// labelTagName implements the label tag name operation.
func labelTagName(key string, value string) string {
	key = sanitizePolicyTagSegment(key)
	value = sanitizePolicyTagSegment(value)
	if key == "" || value == "" {
		return ""
	}
	return "tag:tastecode-" + key + "-" + value
}

// sanitizePolicyTagSegment implements the sanitize policy tag segment operation.
func sanitizePolicyTagSegment(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// policyPatchProposal implements the policy patch proposal operation.
func policyPatchProposal(preview PolicyPreview, options PolicyPreviewOptions) *PolicyPatchProposal {
	proposal := PolicyPatchProposal{}
	for _, check := range preview.TagOwnershipChecks {
		if check.ExplicitlyAssignable {
			continue
		}
		owners := []string{check.Tag}
		if check.Declared {
			owners = append(check.Owners, check.Tag)
		}
		proposal.TagOwnerUpdates = append(proposal.TagOwnerUpdates, PolicyTagOwnerProposal{
			Tag:    check.Tag,
			Owners: sortedUniqueTags(owners),
		})
		if check.ExactMatchRequired {
			proposal.Notes = append(proposal.Notes, fmt.Sprintf("%s is currently usable only when the auth key or OAuth client requests the exact same tag set; adding a configured tag owner makes assignment explicit.", check.Tag))
		}
	}
	adminGroup := strings.TrimSpace(options.AdminGroup)
	if adminGroup == "" {
		adminGroup = defaultPolicyAdminGroup
	}
	for _, check := range preview.AccessChecks {
		if check.Allowed {
			continue
		}
		dst := check.DestinationTag
		if check.Port > 0 {
			dst = fmt.Sprintf("%s:%d", check.DestinationTag, check.Port)
		} else {
			dst = check.DestinationTag + ":*"
		}
		proposal.AccessRules = append(proposal.AccessRules, PolicyACLProposal{
			Action:      "accept",
			Source:      []string{adminGroup},
			Destination: []string{dst},
		})
	}
	proposal.MissingGroups = append([]string{}, preview.MissingReferencedGroups...)
	if len(proposal.MissingGroups) > 0 {
		proposal.Notes = append(proposal.Notes, "Define missing groups in tailnet policy or identity provider before relying on related owners, ACLs, or grants.")
	}
	proposal.TagOwnerUpdates = sortPolicyTagOwnerProposals(proposal.TagOwnerUpdates)
	proposal.AccessRules = sortPolicyACLProposals(proposal.AccessRules)
	proposal.MissingGroups = sortedUniqueTags(proposal.MissingGroups)
	proposal.Notes = cleanUniqueTags(proposal.Notes)
	proposal.HasChanges = len(proposal.TagOwnerUpdates) > 0 || len(proposal.AccessRules) > 0 || len(proposal.MissingGroups) > 0
	if !proposal.HasChanges {
		return nil
	}
	proposal.HuJSONSnippet = policyPatchHuJSONSnippet(proposal)
	return &proposal
}

// sortPolicyTagOwnerProposals implements the sort policy tag owner proposals operation.
func sortPolicyTagOwnerProposals(proposals []PolicyTagOwnerProposal) []PolicyTagOwnerProposal {
	out := make([]PolicyTagOwnerProposal, 0, len(proposals))
	seen := map[string]bool{}
	for _, proposal := range proposals {
		proposal.Tag = strings.TrimSpace(proposal.Tag)
		proposal.Owners = sortedUniqueTags(proposal.Owners)
		if proposal.Tag == "" || len(proposal.Owners) == 0 || seen[proposal.Tag] {
			continue
		}
		seen[proposal.Tag] = true
		out = append(out, proposal)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Tag < out[j].Tag
	})
	return out
}

// sortPolicyACLProposals implements the sort policy acl proposals operation.
func sortPolicyACLProposals(proposals []PolicyACLProposal) []PolicyACLProposal {
	out := make([]PolicyACLProposal, 0, len(proposals))
	seen := map[string]bool{}
	for _, proposal := range proposals {
		proposal.Action = strings.TrimSpace(proposal.Action)
		proposal.Source = cleanUniqueTags(proposal.Source)
		proposal.Destination = cleanUniqueTags(proposal.Destination)
		key := proposal.Action + "\x00" + strings.Join(proposal.Source, ",") + "\x00" + strings.Join(proposal.Destination, ",")
		if proposal.Action == "" || len(proposal.Source) == 0 || len(proposal.Destination) == 0 || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, proposal)
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.Join(out[i].Destination, ",") + "\x00" + strings.Join(out[i].Source, ",")
		right := strings.Join(out[j].Destination, ",") + "\x00" + strings.Join(out[j].Source, ",")
		return left < right
	})
	return out
}

// policyPatchHuJSONSnippet implements the policy patch hu json snippet operation.
func policyPatchHuJSONSnippet(proposal PolicyPatchProposal) string {
	type policyPatchSnippet struct {
		TagOwners map[string][]string `json:"tagOwners,omitempty"`
		ACLs      []PolicyACLProposal `json:"acls,omitempty"`
	}
	snippet := policyPatchSnippet{}
	if len(proposal.TagOwnerUpdates) > 0 {
		snippet.TagOwners = make(map[string][]string, len(proposal.TagOwnerUpdates))
		for _, update := range proposal.TagOwnerUpdates {
			snippet.TagOwners[update.Tag] = append([]string{}, update.Owners...)
		}
	}
	if len(proposal.AccessRules) > 0 {
		snippet.ACLs = append([]PolicyACLProposal{}, proposal.AccessRules...)
	}
	data, err := json.MarshalIndent(snippet, "", "  ")
	if err != nil || string(data) == "{}" {
		return ""
	}
	return string(data)
}

// missingReferencedPolicyGroups implements the missing referenced policy groups operation.
func missingReferencedPolicyGroups(doc policyPreviewDocument) []string {
	declared := make(map[string]bool, len(doc.Groups))
	for group := range doc.Groups {
		group = strings.TrimSpace(group)
		if group != "" {
			declared[group] = true
		}
	}
	referenced := map[string]bool{}
	for _, owners := range doc.TagOwners {
		for _, owner := range owners {
			addPolicyGroupReference(referenced, owner)
		}
	}
	for _, acl := range doc.ACLs {
		for _, principal := range acl.Source {
			addPolicyGroupReference(referenced, principal)
		}
		for _, principal := range acl.Destination {
			addPolicyGroupReference(referenced, principal)
		}
	}
	for _, grant := range doc.Grants {
		for _, principal := range grant.Source {
			addPolicyGroupReference(referenced, principal)
		}
		for _, principal := range grant.Destination {
			addPolicyGroupReference(referenced, principal)
		}
	}
	missing := make([]string, 0)
	for group := range referenced {
		if !declared[group] {
			missing = append(missing, group)
		}
	}
	sort.Strings(missing)
	return missing
}

// addPolicyGroupReference implements the add policy group reference operation.
func addPolicyGroupReference(referenced map[string]bool, value string) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "group:") {
		return
	}
	if idx := strings.LastIndex(value, ":"); idx > len("group:") {
		value = value[:idx]
	}
	value = strings.TrimSpace(value)
	if value != "" {
		referenced[value] = true
	}
}

// policyAccessChecks implements the policy access checks operation.
func policyAccessChecks(doc policyPreviewDocument, requirements []PolicyAccessRequirement) []PolicyAccessCheck {
	requirements = cleanPolicyAccessRequirements(requirements)
	checks := make([]PolicyAccessCheck, 0, len(requirements))
	for _, req := range requirements {
		check := PolicyAccessCheck{
			Name:           req.Name,
			DestinationTag: req.DestinationTag,
			Port:           req.Port,
		}
		if matchedBy, sources, ok := policyAccessAllowed(doc, req); ok {
			check.Allowed = true
			check.MatchedBy = matchedBy
			check.MatchedSources = sources
		}
		checks = append(checks, check)
	}
	return checks
}

// cleanPolicyAccessRequirements implements the clean policy access requirements operation.
func cleanPolicyAccessRequirements(requirements []PolicyAccessRequirement) []PolicyAccessRequirement {
	out := make([]PolicyAccessRequirement, 0, len(requirements))
	seen := map[string]bool{}
	for _, req := range requirements {
		req.Name = strings.TrimSpace(req.Name)
		req.DestinationTag = strings.TrimSpace(req.DestinationTag)
		if req.Name == "" {
			req.Name = "access"
		}
		if req.DestinationTag == "" {
			continue
		}
		key := fmt.Sprintf("%s\x00%s\x00%d", req.Name, req.DestinationTag, req.Port)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, req)
	}
	return out
}

// policyAccessAllowed implements the policy access allowed operation.
func policyAccessAllowed(doc policyPreviewDocument, req PolicyAccessRequirement) (string, []string, bool) {
	for _, acl := range doc.ACLs {
		if !strings.EqualFold(strings.TrimSpace(acl.Action), "accept") {
			continue
		}
		if len(acl.Source) == 0 {
			continue
		}
		for _, dst := range acl.Destination {
			if aclDestinationAllows(dst, req.DestinationTag, req.Port) {
				return "acl", cleanUniqueTags(acl.Source), true
			}
		}
		for _, port := range acl.Ports {
			if aclDestinationAllows(port, req.DestinationTag, req.Port) {
				return "acl", cleanUniqueTags(acl.Source), true
			}
		}
	}
	for _, grant := range doc.Grants {
		if len(grant.Source) == 0 {
			continue
		}
		if !grantDestinationAllows(grant.Destination, req.DestinationTag) {
			continue
		}
		if grantIPAllows(grant.IP, req.Port) {
			return "grant", cleanUniqueTags(grant.Source), true
		}
	}
	return "", nil, false
}

// aclDestinationAllows implements the acl destination allows operation.
func aclDestinationAllows(value string, destinationTag string, port int) bool {
	host, ports := splitACLDestination(value)
	if host == "*" || host == "*:*" {
		return true
	}
	if strings.TrimSpace(host) != destinationTag {
		return false
	}
	return portSelectorAllows(ports, port)
}

// splitACLDestination implements the split acl destination operation.
func splitACLDestination(value string) (string, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ""
	}
	if value == "*" || value == "*:*" {
		return value, "*"
	}
	idx := strings.LastIndex(value, ":")
	if idx < 0 {
		return value, ""
	}
	prefix := value[:idx]
	ports := value[idx+1:]
	if strings.HasPrefix(prefix, "tag:") || strings.HasPrefix(prefix, "group:") || strings.HasPrefix(prefix, "autogroup:") {
		return prefix, ports
	}
	return value, ""
}

// grantDestinationAllows implements the grant destination allows operation.
func grantDestinationAllows(destinations []string, destinationTag string) bool {
	for _, dst := range destinations {
		dst = strings.TrimSpace(dst)
		if dst == "*" || dst == destinationTag {
			return true
		}
	}
	return false
}

// grantIPAllows implements the grant ip allows operation.
func grantIPAllows(ips []string, port int) bool {
	if port <= 0 {
		return true
	}
	if len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if portSelectorAllows(strings.TrimSpace(ip), port) {
			return true
		}
		if _, ports := splitACLDestination(ip); ports != "" && portSelectorAllows(ports, port) {
			return true
		}
	}
	return false
}

// portSelectorAllows implements the port selector allows operation.
func portSelectorAllows(selector string, port int) bool {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return port <= 0
	}
	if selector == "*" || selector == "*:*" {
		return true
	}
	if strings.Contains(selector, ":") {
		_, selector, _ = strings.Cut(selector, ":")
		selector = strings.TrimSpace(selector)
	}
	for _, part := range strings.Split(selector, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "*" {
			return true
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			if len(bounds) == 2 && portInRange(port, bounds[0], bounds[1]) {
				return true
			}
			continue
		}
		if fmt.Sprint(port) == part {
			return true
		}
	}
	return false
}

// portInRange implements the port in range operation.
func portInRange(port int, start string, end string) bool {
	var first, last int
	if _, err := fmt.Sscanf(strings.TrimSpace(start), "%d", &first); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(end), "%d", &last); err != nil {
		return false
	}
	return first <= port && port <= last
}

// missingTags implements the missing tags operation.
func missingTags(required []string, declared []string) []string {
	declaredSet := make(map[string]bool, len(declared))
	for _, tag := range declared {
		declaredSet[tag] = true
	}
	missing := make([]string, 0, len(required))
	for _, tag := range required {
		if !declaredSet[tag] {
			missing = append(missing, tag)
		}
	}
	return missing
}

// devicesWithUnexpectedTags implements the devices with unexpected tags operation.
func devicesWithUnexpectedTags(devices []DeviceView, required []string) []DeviceTagPreview {
	requiredSet := make(map[string]bool, len(required))
	for _, tag := range required {
		requiredSet[tag] = true
	}
	if len(requiredSet) == 0 {
		return nil
	}
	out := make([]DeviceTagPreview, 0)
	for _, device := range devices {
		tags := cleanUniqueTags(device.Tags)
		if len(tags) == 0 {
			continue
		}
		matchesRuntimeTags := false
		unexpected := make([]string, 0)
		for _, tag := range tags {
			if requiredSet[tag] {
				matchesRuntimeTags = true
			} else {
				unexpected = append(unexpected, tag)
			}
		}
		if !matchesRuntimeTags || len(unexpected) == 0 {
			continue
		}
		sort.Strings(unexpected)
		out = append(out, DeviceTagPreview{
			ID:             strings.TrimSpace(device.ID),
			NodeID:         strings.TrimSpace(device.NodeID),
			Name:           strings.TrimSpace(device.Name),
			Hostname:       strings.TrimSpace(device.Hostname),
			Tags:           tags,
			UnexpectedTags: unexpected,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		left := out[i].Hostname
		if left == "" {
			left = out[i].Name
		}
		if left == "" {
			left = out[i].ID
		}
		right := out[j].Hostname
		if right == "" {
			right = out[j].Name
		}
		if right == "" {
			right = out[j].ID
		}
		return left < right
	})
	return out
}

// cleanUniqueTags implements the clean unique tags operation.
func cleanUniqueTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

// sortedUniqueTags implements the sorted unique tags operation.
func sortedUniqueTags(tags []string) []string {
	tags = cleanUniqueTags(tags)
	sort.Strings(tags)
	return tags
}

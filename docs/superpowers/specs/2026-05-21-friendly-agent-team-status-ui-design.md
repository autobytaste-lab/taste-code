# Friendly Agent Team Status UI Design

Date: 2026-05-21

## Summary

Redesign the agent team status display in the chat conversation so it feels like a calm, friendly team receipt instead of a technical monitor. The default chat view should show a compact inline summary inside the assistant message. Detailed agent activity, raw logs, provider/model routing, and conversation traces remain available, but they are hidden behind a friendly details dialog.

This is a Flutter UI-only design for the first version. The current workforce runtime model already includes the fields needed for the experience: teams, agents, responsibility, status, current activity, errors/blockers, result detail, and conversation traces.

## Goals

- Show agent team progress in chat using friendly role and status language.
- Hide technical details by default.
- Remove the fixed running workforce monitor from the top of the conversation for normal chat.
- Keep a compact completion summary visible after the team finishes.
- Preserve access to current detailed activity and raw technical data through an explicit details action.
- Keep the implementation focused on the existing workforce UI components.

## Non-goals

- No Go runtime schema changes for the first version.
- No new team orchestration behavior.
- No browser/mockup companion work.
- No redesign of general tool-call rows or non-workforce chat messages.

## Current Context

The current Flutter chat UI has these relevant areas:

- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Renders `_WorkforceProgressBlock` inside assistant messages when `message.workforce` exists.
  - Can suppress inline workforce display when a fixed monitor is shown.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Renders `_WorkforceMonitorPanel` above the message list when a team is active.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
  - Contains inline progress, fixed monitor, technical rows, status pills, activity dialog, conversation trace, and workforce helper functions.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart`
  - Provides `RuntimeWorkforce`, `RuntimeWorkforceTeam`, `RuntimeWorkforceAgent`, statuses, responsibilities, activity text, errors, blockers, result detail, and conversation data.

The existing monitor is technically useful but too prominent and detailed for the default chat experience.

## UX Design

### Default inline chat summary

When an agent team is running or completed, the assistant message should show one compact friendly card. The card is collapsed by default and contains:

- A friendly headline.
- Count summary.
- Friendly role/status chips.
- A `View team details` action.

There should be no fixed workforce monitor above the conversation in normal chat. The latest assistant message owns the visible team status.

Example running state:

```text
Team is working
4 agents · 1 working · 3 waiting
Builder Working · Tester Waiting · Reviewer Waiting · Researcher Waiting
[View team details]
```

Example completed state:

```text
Team finished
4 agents · all done
Builder Done · Tester Done · Reviewer Done · Researcher Done
[View team details]
```

Example attention state:

```text
Team needs attention
4 agents · 1 needs help · 3 done
Builder Done · Tester Needs help · Reviewer Done · Researcher Done
[View team details]
```

The completed summary remains visible as a compact receipt after the turn finishes.

### Friendly role labels

Map raw responsibility strings to friendly persona names before rendering them in the chat summary or the friendly dialog.

| Raw responsibility examples | Friendly label |
| --- | --- |
| `implement`, `implementation`, `build`, `code`, `frontend`, `backend` | Builder |
| `qa`, `test`, `verify`, `validation` | Tester |
| `review`, `pr_review`, `security_review` | Reviewer |
| `research`, `analysis`, `discovery` | Researcher |
| `plan`, `architecture`, `design` | Planner |
| `docs`, `documentation` | Writer |
| `debug`, `fix` | Debugger |
| empty or unknown | Agent |

If duplicate labels appear in the same team, disambiguate only when needed with short suffixes such as `Builder 1` and `Builder 2`.

### Friendly status labels

Normalize raw agent status into friendly statuses.

| Runtime condition | Friendly status |
| --- | --- |
| `running`, `working`, `in_progress`, `active` | Working |
| `queued`, `pending`, `waiting`, `created`, `recovering` | Waiting |
| `completed`, `complete`, `done` | Done |
| `failed`, `error`, non-empty error, or non-empty blocker | Needs help |
| unknown while team is active | Waiting |
| unknown after team is inactive | Unknown |

Raw status strings should not be the primary chat UI language. They can appear inside technical details.

## Details Dialog Design

Clicking `View team details` opens a friendly-first dialog. It should not open directly into the current technical table.

The dialog header summarizes the run:

```text
Team details
Team is working · 4 agents · 1 working · 3 waiting
```

The body shows friendly agent cards. Each card uses the friendly role and friendly status as the primary text.

Example cards:

```text
Builder · Working
Currently editing the app UI
[Technical details]

Tester · Waiting
Waiting to verify the changes
[Technical details]
```

The one-line activity sentence should be readable: trim whitespace, collapse repeated whitespace, keep to one or two short lines, and avoid dumping raw JSON or long logs.

If an agent needs attention, the card should be visually emphasized while staying friendly:

```text
Tester · Needs help
Verification hit a problem
[Technical details]
```

Technical details are hidden by default. Expanding `Technical details` may reveal:

- Actual agent name/id.
- Raw responsibility.
- Raw status.
- Team name.
- Provider/model route.
- Current activity.
- Result summary/detail.
- Full activity/conversation trace.
- Full error or blocker text.

This preserves current debugging value without making the default conversation view feel technical.

## Component Boundaries

Keep changes in the existing workforce presentation area.

Recommended helper/model boundaries near `conversation_workforce.dart`:

- `FriendlyWorkforceRole`
  - Converts `RuntimeWorkforceAgent.responsibility` to Builder/Tester/Reviewer/etc.
- `FriendlyWorkforceStatus`
  - Converts raw status plus error/blocker context into Working/Waiting/Done/Needs help/Unknown.
- `FriendlyWorkforceSummary`
  - Computes headline, counts, attention/completion state, sorted visible agents, and display chips.

Recommended widgets:

- `_FriendlyWorkforceSummaryCard`
  - Compact inline card rendered inside assistant messages.
- `_FriendlyAgentStatusChip`
  - Role/status chip used by the summary card.
- `_FriendlyWorkforceDetailsDialog`
  - Friendly-first dialog opened by `View team details`.
- `_FriendlyAgentDetailCard`
  - Dialog card for one agent.
- `_AgentTechnicalDetailsSection`
  - Collapsed technical details section that can reuse existing trace/detail rendering.

Existing technical monitor logic should not be deleted unless it becomes unreachable and safely replaced. Prefer reusing existing trace/detail pieces inside the technical details section.

## Behavior Changes

1. Do not render `_WorkforceMonitorPanel` as a fixed panel above the conversation in normal chat.
2. Render the friendly inline summary from the assistant message workforce data.
3. Keep completed workforce summaries visible as compact receipts.
4. Use friendly role/status labels in default summary and friendly dialog.
5. Hide raw activity, route, model, provider, and conversation trace until the user opens details.
6. Show errors/blockers as `Needs help` in the friendly UI, with full text only in technical details.

## State Handling

- Running team: headline `Team is working`; show active/waiting/done counts.
- Waiting/queued team: headline `Team is getting ready`; show waiting roles.
- Completed team: headline `Team finished`; keep receipt visible.
- Failed or blocked team: headline `Team needs attention`; affected agents show `Needs help`.
- Missing agent detail but team counts exist: show `Team is working` or the appropriate team headline plus `status details loading`.
- Unknown agent status: show `Waiting` while the team is active; show `Unknown` after the team is inactive.

## Accessibility

- Summary card semantics should announce headline and counts, for example: `Team is working, 4 agents, 1 working, 3 waiting`.
- `View team details` should be keyboard reachable and have a clear semantic label.
- Agent cards should announce friendly role, status, and issue state.
- Technical details toggles should announce expanded/collapsed state.

## Testing Plan

Add or update Flutter widget tests for:

1. Active workforce no longer renders a fixed monitor above the conversation.
2. Latest assistant message renders the compact friendly summary card.
3. Role mapping examples:
   - `implement` maps to Builder.
   - `qa` maps to Tester.
   - `review` maps to Reviewer.
   - `research` maps to Researcher.
4. Status mapping examples:
   - `running` maps to Working.
   - `pending` maps to Waiting.
   - `completed` maps to Done.
   - error or blocker maps to Needs help.
5. Completed workforce remains visible as a compact receipt.
6. `View team details` opens a friendly-first details dialog.
7. Raw technical details are hidden until expanded.
8. Missing/partial workforce details produce a safe count-only summary instead of an empty or broken UI.

## Acceptance Criteria

- Chat shows a calm inline team summary instead of a technical monitor by default.
- No fixed top workforce monitor appears during a normal active team run.
- Friendly role and status labels are used in the summary and details dialog.
- The completed team summary remains visible after completion.
- Details are available through `View team details`.
- Raw technical information is hidden until the user explicitly expands technical details.
- Existing detailed data remains accessible for debugging.
- Widget tests cover friendly mappings, visibility behavior, dialog behavior, and error/partial-data behavior.

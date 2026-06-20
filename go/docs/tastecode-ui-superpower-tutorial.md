# TasteCode UI AutoByTaste Mode Tutorial

This tutorial shows how to use AutoByTaste mode in `tastecode_ui` to build software with guided workflows. It is written for end users of the app, not plugin authors.

AutoByTaste mode helps the assistant choose a disciplined software-development process before it starts changing code. You can use it for new features, bug fixes, planning, tests, code review, and finishing a development branch.

## What AutoByTaste Mode Does

AutoByTaste mode adds software-building workflows to normal TasteCode chat:

- **Brainstorm**: clarify the idea before implementation.
- **Plan**: turn an approved direction into implementation steps.
- **TDD**: write or update tests before the implementation.
- **Debug**: investigate symptoms and find the root cause before changing code.
- **Review**: inspect current work for risks, missing tests, and regressions.
- **Finish**: verify the branch and prepare the work to merge, keep, or discard.

You do not need to type slash commands. TasteCode loads the AutoByTaste guidance automatically in the background.

## When To Use It

Use AutoByTaste mode when the work benefits from a careful engineering workflow:

- Building a feature from an idea.
- Fixing a bug you do not fully understand yet.
- Refactoring code with risk of regressions.
- Adding tests around existing behavior.
- Reviewing code before commit or pull request.
- Wrapping up a branch after implementation.

Use Default mode for simple questions, explanations, or quick one-off prompts. Use GSD mode when you want the larger product-builder workflow with planning files and roadmap phases.

## Start AutoByTaste Mode

1. Open TasteCode UI.
2. Open the project workspace you want to work on.
3. In the chat header, click the mode button until it shows **AutoByTaste**.
4. Start a new chat or use the AutoByTaste landing shown in the empty chat.

The mode cycles:

```text
Default -> GSD -> AutoByTaste -> Default
```

When AutoByTaste mode is active, the first normal message in the chat automatically loads the `using-AutoByTaste` guidance. The message shown in chat remains your normal task text.

## Fast Path: Type A Normal Task

The simplest way to use AutoByTaste mode is to type what you want:

```text
Add Google OAuth login to this app.
```

TasteCode will automatically load the AutoByTaste bootstrap for that chat. The assistant should then choose the right workflow, usually brainstorming or planning for a new feature.

Good prompts are specific about the outcome:

```text
Add password reset to the existing login flow. Keep the current UI style and add tests for the reset-token validation.
```

```text
The checkout page sometimes shows a blank screen after applying a coupon. Find the cause and fix it.
```

```text
Review the current changes before I commit. Focus on regressions, missing tests, and risky edge cases.
```

## Use Workflow Cards

On the AutoByTaste landing, use the workflow cards when you already know the kind of work you want.

### Brainstorm

Use **Brainstorm** when the idea is not fully shaped yet.

Example task context:

```text
I want a lightweight CRM dashboard for tracking leads, follow-ups, and deal stages.
```

The assistant should ask clarifying questions, explore options, and avoid jumping straight to implementation until the direction is clear.

### Plan

Use **Plan** when the goal is clear but the implementation needs structure.

Example task context:

```text
Implement the new analytics dashboard using the existing chart components and current API client.
```

The assistant should produce a practical implementation plan before editing files.

### TDD

Use **TDD** when you want tests to drive the change.

Example task context:

```text
Add validation for duplicate team names. Start by writing the failing test.
```

The assistant should write or update a failing test first, make the smallest code change to pass it, then refactor if needed.

### Debug

Use **Debug** when something is broken and the cause is unknown.

Example task context:

```text
The billing settings page saves successfully but reloads with the old value.
```

The assistant should reproduce or inspect the failure, trace the data path, and identify the root cause before applying a fix.

### Review

Use **Review** when work is already done and you want a quality check.

Example task context:

```text
Review my current git diff for bugs, risky behavior changes, and missing tests.
```

The assistant should prioritize findings and point to concrete files or lines where possible.

### Finish

Use **Finish** when you believe the branch is ready.

Example task context:

```text
Finish this branch: run the relevant checks, summarize the change, and tell me what remains before merge.
```

The assistant should verify the work, summarize what changed, and identify any remaining risk.

## Recommended Build Flow

For a new feature, use this sequence:

1. **Brainstorm** the product behavior and constraints.
2. **Plan** the implementation after the direction is clear.
3. **TDD** for the first risky or important behavior.
4. Type normal follow-up prompts while implementation continues.
5. **Review** the changed files.
6. **Finish** the branch.

For a bug fix, use this sequence:

1. **Debug** the symptom and root cause.
2. **TDD** the failing behavior if it can be tested.
3. Implement the fix.
4. **Review** the diff.
5. **Finish** the branch.

## Tips For Better Results

Give the assistant the context it needs:

- Name the screen, command, API, or behavior that should change.
- Mention expected behavior and actual behavior for bugs.
- Say whether the assistant may edit code or should only inspect first.
- Attach relevant files or screenshots when useful.
- Ask for a review before committing risky work.

Avoid vague prompts like:

```text
Make it better.
```

Prefer:

```text
Improve the project settings page so users can rename a workspace, validate empty names, and see a success message after save.
```

## What You Should See

In AutoByTaste mode:

- The header mode badge shows AutoByTaste.
- The empty chat shows AutoByTaste workflow cards.
- Sending a normal task does not display a `/AutoByTaste` command.
- Workflow card actions show friendly chat text such as `Debug: ...` or `Plan: ...`.
- The assistant may ask focused questions before editing when the workflow requires it.

## Troubleshooting

If the assistant starts implementing too early, say:

```text
Pause implementation and use the planning workflow first.
```

If the assistant guesses at a bug fix without proof, say:

```text
Use the debugging workflow. Show the evidence for the root cause before changing code.
```

If the assistant skips tests for important behavior, say:

```text
Use the TDD workflow for this change.
```

If you see a raw `/AutoByTaste ...` command in the chat UI during normal use, that is a UI bug. AutoByTaste commands should be hidden from end users.

## Related Docs

- `go/docs/tastecode-ui-AutoByTaste-skill-loading.md` explains the technical loading path for maintainers.
- `go/docs/gsd-tutorial.md` explains the separate GSD workflow for roadmap-driven project automation.

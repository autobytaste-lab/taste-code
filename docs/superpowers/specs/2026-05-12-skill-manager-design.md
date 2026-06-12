# Skill Manager Design

Date: 2026-05-12
Status: Approved design for implementation planning

## Summary

TasteCode will add a complete Skill Manager feature in the existing Flutter Plugins page backed by first-class Go runtime APIs. The manager is a unified skill hub for filesystem skills, bundled AutoByTaste skills, and plugin-provided skills. It lets users browse, search, view, create, edit, copy, delete, validate, and run skills.

Newly created skills use raw Markdown and are written only to the TasteCode-native project root:

```text
.tastecode/skills/<slug>/SKILL.md
```

Running a skill creates a new skill-scoped chat named after the skill. That chat shows a welcome message, displays active skill annotations, and keeps an ordered stack of one or more active skills. The composer shows active skill prefixes, and every prompt in that chat includes the active skill context in stack order until the user changes the stack.

## Goals

- Provide a unified Skills area inside the existing Plugins page.
- Reuse the existing Go `internal/skills.Manager` discovery and loading behavior.
- Continue discovering compatible project and user roots such as `.claude`, `.tastecode`, `.codex`, `.agents`, `.omc`, and global roots.
- Add TasteCode-native creation/edit/delete support under `.tastecode/skills/<slug>/SKILL.md`.
- Display bundled AutoByTaste and plugin skills as read-only runnable catalog entries.
- Support multiple active skills per chat in an ordered stack.
- Persist skill-scoped chat metadata so sessions restore badges, prefixes, and prompt behavior.
- Keep file writes constrained, explicit, and safe.

## Non-goals

- Editing bundled, plugin, global, `.claude`, `.codex`, `.agents`, or `.omc` skills in place.
- Introducing a new JSON skill format. Markdown remains the source of truth.
- Building a separate AutoByTaste-only management page.
- Replacing the existing AutoByTaste workflow panel. The Skill Manager complements it from the Plugins page.
- Implementing full collaborative role management if the current auth model does not already expose it. V1 reuses existing protected API boundaries and explicit confirmations.

## Chosen approach

Use a unified catalog plus session skill stack.

The Go runtime exposes a Skill Manager service/API that combines filesystem-discovered skills, bundled AutoByTaste skills, and plugin-provided skills into one normalized catalog. Filesystem skills discovered from compatibility roots remain visible. Bundled, plugin, global, and compatibility-root skills are read-only unless copied into `.tastecode/skills`.

The Flutter Plugins page becomes the main management surface. Running a skill creates or updates skill-scoped chat/session metadata so skill usage is not just a one-time prompt insertion.

This approach is preferred because it builds on existing code, provides the complete user-facing feature, and avoids a heavy gateway-first data model for v1.

## Product and UX design

The Skill Manager lives in the existing Plugins page as a full management surface. It presents a unified Skills area where users can browse and search all available skill entries:

- project/user filesystem skills discovered by the Go skill manager
- read-only bundled AutoByTaste/plugin skills
- source labels such as Project, User, Bundled, Plugin, Editable, and Read-only

V1 supports:

- search and filtering
- viewing skill metadata and Markdown content
- creating new project skills
- editing project-local skills as raw Markdown
- removing project-local skills with explicit confirmation
- copying read-only/global/bundled/plugin skills into project skills
- running one or more skills as chat context
- displaying doctor/validation warnings for discovery and duplicate/conflict issues

New skills are always written to `.tastecode/skills/<slug>/SKILL.md`. Existing discovered skills remain readable from compatibility roots, but v1 only edits or removes project-local `.tastecode/skills/<slug>/SKILL.md` skills.

Running a skill from the Plugins page creates a new skill-scoped chat. The chat title is the skill name. The conversation shows a welcome agent-style message. The composer shows the active skill prefix. Multiple active skills can be attached to a chat and are shown as ordered badges/annotations.

## Go runtime architecture

### Skill service

Extend or wrap `go/internal/skills.Manager` with a runtime-facing Skill Manager service. It should provide normalized catalog operations without making Flutter orchestrate raw CLI commands.

Responsibilities:

- discover filesystem skills using existing root logic
- expose catalog entries with ID, name, description, source type, mutability, path, origin, and format
- load Markdown content safely
- create `.tastecode/skills/<slug>/SKILL.md`
- update editable `.tastecode/skills/<slug>/SKILL.md`
- remove editable project-local `.tastecode/skills/<slug>` directories
- copy read-only/global/bundled/plugin skills into `.tastecode/skills`
- run doctor and validation checks
- include bundled/plugin skills as read-only runnable entries

The existing `Manager.ProjectSkillsDir()` writes to `.claude/skills`. Add a TasteCode-native project root for new writes:

```go
TasteCodeProjectSkillsDir() => <workspace>/.tastecode/skills
```

Discovery continues to include `.claude` and other compatible roots. Creation, editing, copying, and deletion default to `.tastecode/skills`.

### API boundary

Expose web/runtime endpoints for Flutter, for example:

- `GET /api/skills?workspace=...`
- `GET /api/skills/{id}`
- `POST /api/skills`
- `PUT /api/skills/{id}`
- `DELETE /api/skills/{id}`
- `POST /api/skills/{id}/copy`
- `GET /api/skills/doctor`
- chat/session APIs that create a chat with active skill stack metadata

The API must not accept arbitrary file paths for writes. Skill IDs resolve through the catalog. Edit and delete operations must verify that the resolved path is under `.tastecode/skills`.

### Bundled and plugin integration

Bundled AutoByTaste and plugin skills appear as read-only catalog entries. Loading and running them can reuse existing plugin metadata or AutoByTaste tooling. They are not editable until copied into project skills.

## Chat and session behavior

A skill-scoped chat stores an ordered skill stack such as:

```json
[
  {
    "id": "project:code-review",
    "name": "code-review",
    "source": "project",
    "path": ".tastecode/skills/code-review/SKILL.md",
    "primary": true
  },
  {
    "id": "bundled:AutoByTaste:systematic-debugging",
    "name": "systematic-debugging",
    "source": "bundled",
    "primary": false
  }
]
```

The first selected skill is primary by default. Additional skills can be added later. Stack order controls prompt composition order.

When a user runs a skill, TasteCode creates a new chat/session with:

- title equal to the primary skill name
- active skill stack annotation
- a first visible welcome message for the skill
- composer prefixes for active skills, such as `@code-review` or `$code-review`
- prompt composition that includes active skill Markdown before the user prompt

Skill-scoped chats remain tied to their active skill stack for every future message until the user removes or reorders skills.

For gated AutoByTaste skills, the relevant hard gate remains visible and must not be bypassed. Ordinary local skills are context unless their Markdown explicitly defines workflow constraints.

Skill stack metadata should live in existing chat/session persistence where possible. Restoring a session must restore skill badges, prefixes, welcome context, and prompt composition. Gateway-backed APIs may expose the same metadata for reload/remote use, but v1 should avoid a large new gateway database model unless existing session persistence cannot represent the data cleanly.

## Flutter Plugins page UI

The Plugins page gets a dedicated Skills section or tab with a master/detail layout.

### List area

- search box
- filters: All, Project, User, Bundled, Plugin, Editable, Read-only
- rows with skill name, description, source badge, editable/read-only badge, and validation warning badge

### Detail/editor area

- metadata header with name, source, path/origin, and editable/read-only status
- Markdown viewer/editor
- action bar

### Editable project skill actions

For `.tastecode/skills/<slug>/SKILL.md` skills:

- Edit Markdown
- Save
- Rename by creating a new slug path and removing or migrating the old path after confirmation
- Delete with explicit confirmation
- Run in new chat
- Add to current chat skill stack when a chat is active

### Read-only skill actions

For bundled, plugin, global, or compatibility-root skills:

- View Markdown/details
- Run in new chat
- Add to current chat skill stack
- Copy to project, creating `.tastecode/skills/<slug>/SKILL.md`

### New skill action

The New Skill action prompts for a skill name or slug, creates `.tastecode/skills/<slug>/SKILL.md`, and opens the raw Markdown editor with a starter template. There is no structured form in v1; Markdown is the source of truth.

### Chat integration UI

Launching a skill creates a new chat in history/sidebar named after the skill. The chat header displays active skill badges. The composer displays active skill prefixes. When multiple skills are active, badges show stack order and the user can reorder or remove active skills from a chat header or composer control.

## Error handling, permissions, and safety

### File safety

Create, edit, and delete operations are allowed only under:

```text
<workspace>/.tastecode/skills/<slug>/SKILL.md
```

The Go API must reject:

- absolute paths supplied by the client
- `..` path traversal
- symlinks that escape the project skill root
- edits or removals for bundled, plugin, global, `.claude`, `.codex`, `.agents`, or `.omc` skills
- deletion of anything other than one managed skill directory under `.tastecode/skills`

### Validation

Doctor/validation should surface:

- duplicate skill names across roots
- malformed front matter
- missing `name` or `description`
- unreadable files
- shadowed skills where a project skill overrides another root
- read-only/editable state

Validation warnings should not block running a skill unless loading the skill content fails.

### Confirmations and auth

Deletion requires explicit confirmation. Copying a read-only/global/bundled skill into `.tastecode/skills` warns before overwriting an existing slug. Editing saves atomically and reports parse/path errors clearly.

If the app is connected through gateway/auth, only users with project write permission should create, edit, copy, or delete skills. Read-only users can browse, view, and run skills. If fine-grained roles are unavailable, v1 reuses the existing protected API boundary and still requires explicit destructive confirmations.

### Runtime failures

If loading an active skill fails during prompt composition, the chat shows a visible warning and continues only if at least one active skill loaded successfully. If no active skill loads, the runtime fails the request clearly rather than silently sending an unskilled prompt.

## Testing and acceptance criteria

### Go tests

Add focused tests that verify:

- filesystem skills and bundled/plugin read-only skills appear in the catalog
- mutability is correct by source
- creating a skill writes `.tastecode/skills/<slug>/SKILL.md`
- editing is allowed only for managed `.tastecode` project skills
- path traversal and symlink escapes are rejected
- removing deletes only managed project skill directories
- copying read-only/global/bundled skills creates project skills
- doctor reports duplicates and malformed skills
- chat/session metadata persists active skill stacks
- prompt composition includes active skill Markdown in stack order
- gated AutoByTaste skills preserve workflow gate expectations

### Flutter tests

Add tests that verify:

- Plugins page renders the Skills section
- search, filters, and source badges work
- read-only skills disable editing but allow run and copy
- editable project skills allow Markdown edit, save, and delete
- New Skill creates and opens the editor
- Run Skill creates or requests a new skill-scoped chat
- skill badges and composer prefixes render for one or more active skills
- errors render for validation, load, save, and delete failures

### Manual acceptance flow

1. Create a skill named `API Reviewer` from the Plugins page.
2. Confirm `.tastecode/skills/api-reviewer/SKILL.md` is created.
3. Edit Markdown and save.
4. Run the skill.
5. Confirm a new chat appears titled `API Reviewer`.
6. Confirm welcome message, skill badge, and composer prefix appear.
7. Add a second skill to the same chat.
8. Confirm both skill prefixes and badges appear in stack order.
9. Send a prompt and confirm the runtime includes both skill contexts.
10. Delete the project skill after confirmation.
11. Confirm bundled/read-only skills cannot be edited directly but can be copied.

## Open implementation notes

- Prefer adding small focused files rather than growing already-large UI or command files.
- Keep existing `skills` CLI behavior compatible while adding TasteCode-native write support.
- Use existing runtime/web API patterns for Flutter integration.
- Keep gateway persistence changes minimal unless session persistence cannot support active skill stacks.

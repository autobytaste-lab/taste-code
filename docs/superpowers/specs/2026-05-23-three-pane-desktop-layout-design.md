# Three-Pane Desktop Layout Design

## Context

The Flutter desktop UI currently uses a global header above a workspace row. The workspace row already contains the main surfaces: project sidebar, conversation/main surface, and right review panel. Because the header sits above the entire workspace, the right panel begins below the header instead of occupying the full desktop height.

The requested change is to make the desktop UI a true three-part layout:

1. Sidebar pane
2. Conversation pane
3. Right-panel pane

The existing global header controls should mostly become the conversation header. The right panel should display full height, including the space previously occupied by the global header. Mobile and tablet drawer behavior should remain unchanged.

## Approved Direction

Use a desktop-only three-pane shell while reusing the existing header implementation as the conversation header. This combines a low-risk implementation path with the desired visual layout.

The implementation should prefer minimal changes to existing behavior. It should restructure desktop layout composition without redesigning controls, breakpoints, terminal behavior, drawer behavior, or right-panel capabilities.

## Current Desktop Architecture

Current desktop layout is effectively:

```text
Scaffold
└─ SafeArea
   └─ Column
      ├─ _Header
      └─ Workspace row
         ├─ project sidebar
         ├─ conversation/main surface + composer
         └─ right panel
```

This makes `_Header` global to all workspace panes.

## New Desktop Architecture

New desktop layout should be:

```text
Scaffold
└─ SafeArea
   └─ Desktop row, full height
      ├─ Sidebar pane
      ├─ Conversation pane
      │  ├─ _Header, reused as conversation header
      │  ├─ mainSurface
      │  └─ composer
      └─ Right panel pane
```

The key architectural rule is: only desktop changes to the three-pane full-height composition. The existing `_Header` becomes visually owned by the conversation pane. The right panel starts at the top of the desktop shell, aligned with the conversation header top edge.

## Component Ownership

### Sidebar pane

The sidebar pane owns project, history, plugin, search, and provider navigation. It remains resizable and hideable as today.

The first version should not move the current global header controls into the sidebar. The sidebar can keep its existing internal top actions, including:

- New chat
- Search
- Plugins
- Brain/provider manager
- Projects/history sections

If a sidebar header is needed for visual alignment, it should be minimal and local to the sidebar. It must not duplicate the old global header.

### Conversation pane

The conversation pane owns the existing `_Header`.

The following controls stay together in the conversation header:

- Sidebar toggle
- Back/forward icons
- AutoByTaste/project/title area
- New chat
- Git/commit controls
- AutoByTaste badge
- Server control
- Theme toggle
- Terminal toggle
- Developer logs toggle
- Right panel toggle

The conversation pane also owns:

- `mainSurface`
- composer area
- new chat landing behavior

### Right-panel pane

The right-panel pane owns review, artifact, browser, plugin, settings, and AutoByTaste panel content. It should begin at the top of the desktop window, not below the conversation header.

If the existing right-panel tab strip already works as the panel header, the implementation should reuse it. If visual alignment requires a wrapper, add only a thin right-panel header wrapper. Do not add a second global app header.

When the right panel is hidden, the conversation pane expands into the freed width.

## Layout Behavior

### Sidebar visibility and resizing

The left sidebar keeps the current visibility rules:

- Visible only on non-mobile layouts where current breakpoint logic allows it.
- Hidden when the right panel is expanded, matching current behavior.
- Width remains controlled by `state.leftSidebarWidth`.
- Existing drag handle behavior remains.

### Conversation expansion

The conversation pane is the flexible center area. It should:

- Fill all remaining width between the sidebar and right panel.
- Expand when the right panel is hidden.
- Expand when the sidebar is hidden.
- Contain its own header at the top.
- Keep the composer attached to the bottom of the conversation pane.

### Right-panel visibility and resizing

The right panel keeps the current visibility rules:

- It appears only when `showRight` is true.
- It uses `state.rightPanelWidth`.
- Existing resize handle behavior remains.
- If `rightPanelExpanded` is true, the right panel consumes the main workspace area as it does today.
- Its top edge starts at the top of the desktop shell, aligned with the top of the conversation header.

### Terminal and developer logs

Terminal and developer logs behavior should remain functionally unchanged:

- Desktop terminal panel remains at the bottom.
- Developer logs remain a floating overlay.
- Existing sizing constraints remain.

If layout changes affect terminal positioning, preserve current behavior instead of redesigning it.

## Responsive Behavior

### Desktop

Desktop gets the new three-pane full-height layout. The implementation should follow existing breakpoint and state logic, including:

- `state.mobileLayout == false`
- existing constants such as `tcTabletBreakpoint` and `tcDesktopReviewBreakpoint`
- existing `showLeft`, `showRight`, and `rightPanelExpanded` intent

### Mobile and tablet drawer mode

Mobile behavior remains as-is:

```text
SafeArea
└─ Column
   ├─ existing _Header
   └─ body using drawers
```

The left project sidebar remains the mobile drawer. The right review panel remains the end drawer. The project does not introduce a cramped three-column layout on small screens.

### Intermediate widths

For intermediate widths where the app is not mobile but cannot show all panes comfortably, preserve current breakpoint behavior:

- hide or show sidebar according to existing rules
- hide or show right panel according to existing rules
- use drawer behavior only for mobile mode

The design does not introduce new responsive breakpoints.

## Testing and Acceptance

### Widget test coverage

Add or update Flutter widget tests where practical to verify:

- Desktop layout places the conversation header inside the conversation column rather than above the whole workspace.
- Right panel can occupy full desktop height, starting at the same top level as the conversation column.
- Hiding the right panel lets the conversation column expand.
- Mobile layout still uses the current header and drawer behavior.
- Existing toggles remain wired:
  - sidebar toggle
  - right panel toggle
  - terminal toggle
  - developer logs toggle

### Manual acceptance

Manual acceptance should check:

- Desktop shows three visual zones only: sidebar, conversation, right panel.
- The right panel no longer starts below the old global header.
- Existing header controls appear in the conversation header.
- Resizing left and right panes still works.
- The composer stays attached to the bottom of the conversation pane.
- Terminal and developer logs still appear in expected positions.
- Mobile and tablet behavior is unchanged.

### Regression risks

The main risks are layout regressions:

- overflow in narrower desktop widths
- misplaced resize handles
- duplicated header controls
- right panel losing tab/header controls
- terminal overlay conflict with full-height panes

Implementation should preserve current behavior whenever there is a conflict between a layout cleanup and existing functionality.

## Out of Scope

This design does not include:

- redesigning mobile or tablet drawer behavior
- redistributing header controls into sidebar or right-panel headers
- changing breakpoint constants
- redesigning terminal or developer logs
- changing right-panel tabs or review panel capabilities
- changing conversation message rendering or composer behavior

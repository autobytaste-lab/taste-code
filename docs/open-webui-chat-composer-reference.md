# Open WebUI → Taste-Code Chat Composer Reference

## Overview

This document maps **Open WebUI's** chat input component architecture, layout, colors, and styling patterns to **taste-code's** existing Flutter/Dart implementation. The goal is to use Open WebUI as a reference for layout structure, color schemes, component positioning, and visual design while keeping taste-code's native tech stack (Flutter + Dart).

---

## 1. Tech Stack Comparison

| Aspect | Open WebUI | Taste-Code |
|--------|-----------|------------|
| **Framework** | Svelte (TypeScript) | Flutter/Dart |
| **Styling** | Tailwind CSS | Flutter widgets + custom `TasteCodePalette` |
| **Text Editor** | TipTap/ProseMirror (rich text) | Native `TextField` with multiline support |
| **State Management** | Svelte stores (`$settings`, `$models`) | Flutter state management (provider/riverpod) |
| **Icons** | SVG components | Material Icons (`Icons.*`) |

---

## 2. Layout Structure Comparison

### Open WebUI MessageInput.svelte Template Hierarchy:

```
<form>
  ├── File attachments preview strip
  ├── Text input area (RichTextInput/textarea)
  ├── Quick actions / command suggestions
  └── Footer toolbar
       ├── Left group: Attach, Voice, Tools, Skills
       └── Right group: Stop button, Send button
```

### Taste-Code composer.dart Widget Tree:

```dart
Column(
  children: [
    // Queued inputs / Todo popups / Skill badges (conditional)
    ClipRRect(
      borderRadius: BorderRadius.circular(24), // rounded-3xl
      child: BackdropFilter(blur: 4, 4), // glassmorphism
      child: Column(
        children: [
          // File attachments strip or drop hint
          _ComposerTextInput(),           // Text input area
          const SizedBox(height: 8),
          _ComposerQuickActions(),        // Quick actions (empty in current code)
          const SizedBox(height: 6),
          _ComposerFooter(),              // Footer toolbar
        ],
      ),
    ),
    _ComposerMetaLine(),               // Status bar below composer
  ],
)
```

### ✅ Key Layout Parallels:

| Element | Open WebUI | Taste-Code | Match? |
|---------|-----------|------------|--------|
| **Container shape** | `rounded-3xl` (24px radius) | `BorderRadius.circular(24)` | ✅ Exact match |
| **Glassmorphism** | `BackdropFilter(blur: 4, 4)` | `BackdropFilter(blur: sigmaX: 4, sigmaY: 4)` | ✅ Exact match |
| **Max width constraint** | `maxWidth: 980` (Tailwind) | `BoxConstraints(maxWidth: 980)` | ✅ Exact match |
| **Center alignment** | `Center(child: ConstrainedBox(...))` | Same pattern | ✅ Exact match |
| **Attachment strip** | Above text input | Above text input | ✅ Same position |
| **Text input area** | Middle section | Middle section | ✅ Same position |
| **Quick actions** | Below text input (optional) | Below text input (`_ComposerQuickActions`) | ✅ Same position |
| **Footer toolbar** | Bottom of container | `_ComposerFooter()` at bottom | ✅ Same position |

---

## 3. Color System Mapping

### Open WebUI Uses Tailwind Colors:
- Backgrounds: `bg-black`, `bg-gray-200`, `dark:bg-white`
- Text: `text-white`, `text-gray-700`, `dark:text-gray-300`
- Accents: `text-sky-500`, `bg-sky-50`

### Taste-Code Uses Custom Palette (`lib/src/design/tokens.dart`):

```dart
// DARK MODE (default)
const tcAppBackground = Color(0xff080a0f);      // Deep navy-black
const tcSurface = Color(0xff090b10);             // Slightly lighter surface
const tcConversationBackground = Color(0xff000000); // Pure black
const tcSidebarBackground = Color(0xff05070b);   // Darker than app bg
const tcUserPromptBackground = Color(0xff1e2533); // Blue-gray for user messages
const tcLine = Color(0xff3b4352);                // Border/line color
const tcText = Color(0xfff2f4f8);                // Primary text (off-white)
const tcConversationText = Color(0xffd6dce7);    // Secondary text
const tcMuted = Color(0xffa8b0c0);               // Muted/placeholder text
const tcSoftGrey = Color(0xff242b3a);            // Soft gray backgrounds

// ACCENT COLORS
const tcBlue = Color(0xff7dd3fc);                // Primary accent (light blue)
const tcGreen = Color(0xff83d982);               // Success/positive
const tcRed = Color(0xffff6b8a);                 // Error/danger/send button active
const tcYellow = Color(0xfff0d35a);              // Warning/highlight

// LIGHT MODE
const tcLightAppBackground = Color(0xffffffff);  // White background
const tcLightText = Color(0xff111111);           // Dark text
const tcLightLine = Color(0xffd4d9df);           // Light borders
```

### 🎨 Direct Color Mapping:

| UI Element | Open WebUI (Tailwind) | Taste-Code (Flutter) | Notes |
|-----------|----------------------|---------------------|-------|
| **Composer background** | `bg-black/90` or `white/92` | `elevatedPanel.withValues(alpha: 0.90/0.92)` | Same transparency approach |
| **Border color (dark)** | `border-gray-700` | `palette.line` = `#3b4352` | Similar dark gray |
| **Border color (light)** | `border-gray-300` | `tcLightLine` = `#d4d9df` | Match |
| **Send button active** | `bg-black text-white` | Uses `tcRed` for accent, white text | Different accent choice |
| **Send button disabled** | `bg-gray-200 text-white/50` | `Colors.grey.shade300` with opacity | Similar approach |
| **Placeholder text** | `text-gray-400` | `palette.muted` = `#a8b0c0` (dark) / `#4b5563` (light) | Match |
| **Active tool/skill badge** | `bg-sky-50 text-sky-500` | Uses `yellow.withValues(alpha: 0.12)` blend | Different accent color |

---

## 4. Component Positioning & Spacing

### Desktop Layout (taste-code):

```
┌─────────────────────────────────────────────┐
│  [Skill Badges / Todo Popup]               │ ← Conditional, above composer
│                                             │
│  ┌───────────────────────────────────────┐  │
│  │  📎 Attachments strip                 │  │ ← Above text input
│  ├───────────────────────────────────────┤  │
│  │                                       │  │
│  │  Ask for follow-up changes or         │  │ ← Text input area
│  │  drop files                           │  │    (minLines: 2, maxLines: 8)
│  │                                       │  │
│  ├───────────────────────────────────────┤  │
│  │  [Quick Actions - currently empty]   │  │ ← Below text input
│  ├───────────────────────────────────────┤  │
│  │  📎🎙️ Plan 🔒 Balanced    ⏹️ ➤  │  │ ← Footer toolbar
│  └───────────────────────────────────────┘  │
│                                             │
│  gpt-4.1 • local • main: ✗                │ ← Meta/status line below
└─────────────────────────────────────────────┘
```

### Open WebUI Desktop Layout:

```
┌─────────────────────────────────────────────┐
│  [Skill badges / Command suggestions]      │
│                                             │
│  ┌───────────────────────────────────────┐  │
│  │  📎 File attachments                 │  │
│  ├───────────────────────────────────────┤  │
│  │                                       │  │
│  │  Send a Message                       │  │ ← Rich text editor (TipTap)
│  │                                       │  │    (auto-resize, max-h-96)
│  │                                       │  │
│  ├───────────────────────────────────────┤  │
│  │  /help  /status  /model ...          │  │ ← Quick actions
│  ├───────────────────────────────────────┤  │
│  │  📎🔍🖼️ 🔧 ⚡   ⏹️ ➤     │  │ ← Footer toolbar
│  └───────────────────────────────────────┘  │
└─────────────────────────────────────────────┘
```

### Spacing Values (taste-code):

| Element | Padding/Spacing | Notes |
|---------|----------------|-------|
| **Composer outer padding** | `EdgeInsets.fromLTRB(28, 8, 28, 20)` | Horizontal: 28px, Top: 8px, Bottom: 20px |
| **Inner content padding** | `EdgeInsets.fromLTRB(16, 12, 14, 11)` | Asymmetric for visual balance |
| **Attachment strip margin** | `SizedBox(height: 8)` | Between attachments and text input |
| **Text input to quick actions** | `SizedBox(height: 8)` | Consistent spacing |
| **Quick actions to footer** | `SizedBox(height: 6)` | Tighter spacing |
| **Footer left/right groups** | `SizedBox(width: 24)` | Gap between left and right groups |

---

## 5. Text Input Component Deep Dive

### Open WebUI (RichTextInput.svelte):

```svelte
<RichTextInput
  bind:this={chatInputElement}
  id="chat-input"
  editable={!showInputModal}
  onChange={(content) => {
    prompt = content.md;  // Store as markdown
    inputContent = content;
  }}
  json={true}
  richText={$settings?.richTextInput ?? true}
  messageInput={true}
  showFormattingToolbar={$settings?.showFormattingToolbar ?? false}
  floatingMenuPlacement={'top-start'}
  shiftEnter={!($settings?.ctrlEnterToSend ?? false) && !mobile}
  placeholder={placeholder ? placeholder : $i18n.t('Send a Message')}
  autocomplete={$config?.features?.enable_autocomplete_generation}
/>
```

**Key Features:**
- Rich text editing (bold, italic, code blocks, lists, tables)
- Auto-resize textarea (min height, max-height: 384px/96 tailwind units)
- Markdown export (`content.md`)
- AI autocomplete integration
- Floating menu for formatting
- IME composition handling (Chinese/Japanese/Korean input)

### Taste-Code (_ComposerTextInput):

```dart
TextField(
  controller: controller,
  focusNode: focusNode,
  minLines: mobileLayout ? 3 : 2,    // Minimum lines
  maxLines: mobileLayout ? 10 : 8,   // Maximum lines (auto-scrolls)
  keyboardType: TextInputType.multiline,
  textInputAction: mobileLayout
      ? TextInputAction.send
      : TextInputAction.newline,       // Enter = newline on desktop
  decoration: InputDecoration(
    hintText: 'Ask for follow-up changes or drop files',
    border: InputBorder.none,          // No visible border (uses container)
    isDense: true,
    contentPadding: EdgeInsets.symmetric(vertical: mobileLayout ? 6 : 2),
  ),
  onSubmitted: (_) => onSubmit(),      // Enter submits when focused
  onChanged: (value) {
    // Mobile: auto-submit on newline
    if (!mobileLayout || !value.endsWith('\n')) return;
    controller.value = TextEditingValue(
      text: value.replaceFirst(RegExp(r'\n+$'), ''),
      selection: TextSelection.collapsed(offset: next.length),
    );
    onSubmit();
  },
)
```

**Key Features:**
- Plain text only (no rich text formatting)
- Auto-resize via `minLines`/`maxLines` with auto-scroll
- **Enter key behavior**: Desktop = newline, Mobile = submit
- **Shortcuts**: All Enter variants trigger submit (`ActivateIntent`)
- No markdown export (stores plain text in controller)

### 🔄 Migration Notes:

| Feature | Open WebUI | Taste-Code | Recommendation |
|---------|-----------|------------|----------------|
| **Rich text** | TipTap with full formatting | Plain `TextField` | Keep simple for now; add later if needed |
| **Auto-resize** | Dynamic height, max 384px | `minLines: 2, maxLines: 8` | Similar behavior achieved differently |
| **Enter to send** | Configurable (`ctrlEnterToSend`) | Desktop: Enter=newline, Mobile: Enter=submit | Different default; can be made configurable |
| **Markdown export** | `content.md` property | Plain text only | Add if LLM needs markdown formatting |
| **IME handling** | `compositionstart`/`compositionend` events | Handled by Flutter's `TextField` natively | ✅ Flutter handles this automatically |

---

## 6. Footer Toolbar Layout

### Open WebUI Footer Structure:

```html
<div class="flex justify-between mt-0.5 mb-2.5 mx-0.5 max-w-full">
  <!-- LEFT GROUP -->
  <div class="ml-1 self-end flex items-center flex-1 max-w-[80%]">
    <InputMenu>                          // 📎 Attach files/images
      <button><PlusIcon /></button>
    </InputMenu>
    
    <IntegrationsMenu>                   // 🔍 Web search, 🖼️ Image gen, 🔧 Tools
      <button><ComponentIcon /></button>
    </IntegrationsMenu>
    
    <!-- Active tool/skill badges -->
    {#if selectedToolIds.length > 0}     // 🔧 Tool count badge
    {/if}
    {#if selectedSkillIds.length > 0}    // ⚡ Skill count badge
    {/if}
    {#each toggleFilters as filter}      // Filter chips (🔍, 🖼️, 💻)
    {/each}
  </div>

  <!-- RIGHT GROUP -->
  <div class="self-end flex space-x-1 mr-1 shrink-0 gap-[0.5px]">
    {#if isActive && !prompt && !files}
      <button on:click={stopResponse}> // ⏹️ Stop button (when generating)
        <StopIcon />
      </button>
    {:else}
      <button type="submit" disabled={!canSend}>  // ➤ Send button
        {uploadPending ? <Spinner /> : <SendIcon />}
      </button>
    {/if}
  </div>
</div>
```

### Taste-Code `_ComposerFooter` Structure:

```dart
Row(
  children: [
    // LEFT GROUP (Expanded)
    Expanded(
      child: Align(
        alignment: Alignment.centerLeft,
        child: _ComposerFooterGroup(
          alignment: WrapAlignment.start,
          children: [
            _ComposerAttachSkillMenu(),     // 📎 Attach files/images/plugins/skills
            _voiceButton(),                  // 🎙️ Voice recording button
            _WorkflowModeMenu(value: uiMode),// 🔵 Plan/AutoByTaste/PluginMCP mode selector
            _PermissionModeMenu(value: permissionMode), // 🔒 Read-only/Write/Full access
            _TurnEconomyModeMenu(value: turnEconomyMode), // ⚡ Off/Conservative/Balanced/Aggressive
          ],
        ),
      ),
    ),
    
    SizedBox(width: 24),  // Gap between groups
    
    // RIGHT GROUP (Flexible, aligned right)
    Flexible(
      fit: FlexFit.loose,
      child: Align(
        alignment: Alignment.centerRight,
        child: _ComposerFooterGroup(
          alignment: WrapAlignment.end,
          children: [
            if (attachments.isNotEmpty) _attachmentCount(),  // "2 files" text
            if ((contextWindow?.max ?? 0) > 0) 
              _ComposerContextProgress(contextWindow),       // Context usage circle
            if (busy) _stopButton(),                         // ⏹️ Stop button
            _sendButton(),                                   // ➤ Send button
          ],
        ),
      ),
    ),
  ],
)
```

### 📊 Footer Button Comparison:

| Position | Open WebUI | Taste-Code | Notes |
|----------|-----------|------------|-------|
| **Far left** | 📎 Attach (PlusIcon) | 📎 AttachSkillMenu | ✅ Same purpose |
| **Left** | 🔧 Tools, ⚡ Skills | 🎙️ Voice, 🔵 Mode selector, 🔒 Permissions, ⚡ Economy | Different features |
| **Right** | ⏹️ Stop (conditional), ➤ Send | "X files" count, Context circle, ⏹️ Stop, ➤ Send | ✅ Same right-aligned pattern |

---

## 7. Send Button States

### Open WebUI:

```svelte
<button
  id="send-message-button"
  class="{!(prompt === '' && files.length === 0) || uploadPending
    ? 'bg-black text-white hover:bg-gray-900 dark:bg-white dark:text-black'
    : 'text-white bg-gray-200 dark:text-gray-900 disabled'} 
    transition rounded-full p-1.5 self-center"
  type="submit"
  disabled={(prompt === '' && files.length === 0) || uploadPending}
>
```

**States:**
- **Active**: `bg-black` (dark) / `bg-white` (light), white/black text, hover effect
- **Disabled**: `bg-gray-200` / `bg-gray-700`, reduced opacity
- **Uploading**: Shows `<Spinner>` icon instead of send arrow

### Taste-Code:

```dart
// _sendButton() in composer_footer.dart
InkWell(
  onTap: hasText || files.isNotEmpty ? onSubmit : null,
  borderRadius: BorderRadius.circular(999), // rounded-full equivalent
  child: Container(
    width: 32,
    height: 32,
    decoration: BoxDecoration(
      color: hasText || files.isNotEmpty 
          ? context.tcPalette.red.withValues(alpha: 0.15) // Accent tint
          : Colors.grey.shade300.withValues(alpha: 0.5),  // Disabled gray
      shape: BoxShape.circle,
    ),
    child: Icon(
      Icons.arrow_upward_rounded,  // Send icon (up arrow)
      color: hasText || files.isNotEmpty 
          ? context.tcPalette.red   // Red accent when active
          : Colors.grey.shade400,   // Gray when disabled
      size: 18,
    ),
  ),
)
```

**States:**
- **Active**: `tcRed` (pink/red) icon on tinted background
- **Disabled**: Gray icon, reduced opacity
- **Uploading**: Would show spinner (not yet implemented in current code)

### 🎨 Color Difference:

| State | Open WebUI | Taste-Code | Visual Impact |
|-------|-----------|------------|---------------|
| **Active** | Black/White (neutral) | Red/Pink accent (`#ff6b8a`) | Taste-code uses brand accent color |
| **Disabled** | Gray (#e5e7eb / #374151) | Gray with 50% opacity | Similar muted appearance |

---

## 8. Mobile Layout Differences

### Open WebUI Mobile:
- Single column layout
- Text input and send button in same row (`Row(crossAxisAlignment: CrossAxisAlignment.end)`)
- Quick actions scrollable horizontally below text input
- All footer buttons in second/third rows

### Taste-Code Mobile (`_buildMobileComposer`):

```dart
// Row 1: Text input + Stop/Context/Send buttons (side by side)
Row(
  children: [
    Expanded(child: _ComposerTextInput(...)),
    SizedBox(width: 3),
    if (busy) _stopButton(),
    else if (hasContextProgress) _contextProgress(),
    SizedBox(width: 3),
    _sendButton(),
  ],
)

// Row 2: Quick actions + Mode menus
Row(
  children: [
    Expanded(child: _MobileQuickActionScroller()), // Horizontal scroll
    SizedBox(width: 6),
    _WorkflowModeMenu(compact: true),
    SizedBox(width: 6),
    _PermissionModeMenu(compact: true),
    SizedBox(width: 6),
    _TurnEconomyModeMenu(compact: true),
  ],
)

// Row 3: Attach + Voice buttons (right-aligned)
Row(
  mainAxisAlignment: MainAxisAlignment.end,
  children: [
    _MobileAttachSkillMenu(),
    SizedBox(width: 6),
    _voiceButton(),
  ],
)
```

### 📱 Key Mobile Differences:

| Aspect | Open WebUI | Taste-Code | Notes |
|--------|-----------|------------|-------|
| **Input + Send** | Separate rows or stacked | Same row (side-by-side) | More compact in taste-code |
| **Quick actions** | Vertical list | Horizontal scroll (`SingleChildScrollView`) | Better for mobile screen width |
| **Footer buttons** | All in one area | Split across 2-3 rows | Different organization |

---

## 9. Glassmorphism & Container Styling

### Open WebUI:

```svelte
<div class="relative">
  <div class="absolute inset-0 bg-black/80 backdrop-blur-sm rounded-3xl" />
  <!-- Content -->
</div>
```

**CSS approach:**
- `bg-black/80` = 80% opacity black overlay
- `backdrop-blur-sm` = subtle blur (4px)
- `rounded-3xl` = 24px border radius

### Taste-Code:

```dart
ClipRRect(
  borderRadius: BorderRadius.circular(24), // Exact same radius
  child: BackdropFilter(
    filter: ui.ImageFilter.blur(sigmaX: 4, sigmaY: 4), // Same blur amount
    child: DecoratedBox(
      decoration: BoxDecoration(
        color: palette.elevatedPanel.withValues(alpha: palette.darkPanels ? 0.90 : 0.92),
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: dropActive ? palette.selectedBorder : palette.line, width: ...),
        boxShadow: [
          BoxShadow(
            color: palette.shadow.withValues(alpha: palette.darkPanels ? 0.34 : 1),
            blurRadius: palette.darkPanels ? 18 : 22,
            offset: const Offset(0, 10),
          ),
        ],
      ),
    ),
  ),
)
```

### ✅ Exact Parallels:

| Property | Open WebUI | Taste-Code | Match? |
|----------|-----------|------------|--------|
| **Border radius** | `rounded-3xl` (24px) | `BorderRadius.circular(24)` | ✅ Exact |
| **Blur amount** | `backdrop-blur-sm` (~4px) | `blur(sigmaX: 4, sigmaY: 4)` | ✅ Exact |
| **Background opacity** | `bg-black/80` (80%) | `alpha: 0.90/0.92` (90-92%) | Similar |
| **Shadow blur** | Default Tailwind shadow | `blurRadius: 18-22` | Comparable |

---

## 10. Quick Actions / Command Suggestions

### Open WebUI:
- Slash commands (`/help`, `/status`, `/model`, etc.) shown in a popup when typing `/`
- Each command has an icon, name, description, and optional example
- Click to insert into text input
- Max 8 results displayed in scrollable list

### Taste-Code:
```dart
// _SlashCommandGuidePopup (in composer_actions.dart)
Container(
  constraints: BoxConstraints(maxHeight: mobileLayout ? 245 : 310),
  padding: EdgeInsets.all(10),
  decoration: BoxDecoration(
    color: context.tcPalette.surface,
    borderRadius: BorderRadius.circular(16), // rounded-2xl
    border: Border.all(color: context.tcPalette.line),
    boxShadow: [BoxShadow(...)],
  ),
  child: Column(
    children: [
      Row(children: [Icon(Icons.keyboard_command_key), Text('Slash commands')]),
      Flexible(child: SingleChildScrollView(child: /* command list */)),
    ],
  ),
)
```

**Available commands in taste-code:**
- `/help` - Show all available slash commands
- `/status` - Show session/model/provider status
- `/model` - Switch active model
- `/provider` - List/switch provider
- `/permissions` - Switch permission mode
- `/mcp` - Inspect MCP servers/tools
- `/gsd` - GSD product-building workflows
- `/AutoByTaste` - AutoByTaste skills
- `/plugin` - Manage plugins
- `/diff` - Show git diff
- `/review` - Review code changes
- `/commit` - Generate commit message

---

## 11. Context Window Progress Indicator

### Open WebUI:
- Shows context usage as a percentage or token count near the send button
- Color-coded: green (<75%), yellow (75-92%), red (>92%)

### Taste-Code (`_ComposerContextProgress`):

```dart
SizedBox(
  width: 28,
  height: 28,
  child: Stack(
    alignment: Alignment.center,
    children: [
      CircularProgressIndicator(
        value: pct, // 0.0 to 1.0
        strokeWidth: 3,
        backgroundColor: const Color(0x303b4352), // Transparent gray
        valueColor: AlwaysStoppedAnimation(color), // Green/Yellow/Red
      ),
      Text('$percent', style: TextStyle(fontSize: 8, color: color)),
    ],
  ),
)
```

**Color thresholds:**
- **Green** (`tcGreen` = `#83d982`): <75% usage
- **Yellow** (`tcYellow` = `#f0d35a`): 75-92% usage  
- **Red** (`tcRed` = `#ff6b8a`): >92% usage

---

## 12. Drop Zone / File Drag & Drop

### Open WebUI:
- Visual feedback when dragging files over the input area
- Shows a drop hint/message
- Files appear as chips/attachments above the text input

### Taste-Code:

```dart
// In _Composer widget's build method:
DropTarget(
  onDragEntered: (_) => onDropActiveChanged(true),
  onDragExited: (_) => onDropActiveChanged(false,
  onDragDone: (details) {
    onDropActiveChanged(false);
    onFilesDropped(details.files);
  },
  child: composer, // The entire composer container
)

// Inside the composer:
if (attachments.isNotEmpty) ...[
  _AttachmentStrip(attachments: attachments, onRemove: onRemoveAttachment),
  SizedBox(height: 8),
] else if (dropActive) ...[
  const _DropHint(), // Shows "Drop files here" message
  SizedBox(height: 8),
],
```

**Visual feedback:**
- When `dropActive` is true, the composer border changes to `palette.selectedBorder` (yellow accent in dark mode)
- `_DropHint` widget shows a centered message during drag-over state

---

## 13. Skill Mention System (@mentions)

### Open WebUI:
- Type `@` followed by skill name to mention/add a skill
- Shows autocomplete popup with matching skills
- Inserts `@skill-name` into the text input

### Taste-Code:

```dart
// _SkillMentionGuideQuery (in composer_actions.dart)
String? _skillMentionGuideQuery(TextEditingValue value) {
  final text = value.text;
  final selection = value.selection;
  // ... validation logic ...
  
  final beforeCursor = text.substring(0, cursor);
  final lineStart = beforeCursor.lastIndexOf('\n') + 1;
  final linePrefix = beforeCursor.substring(lineStart);
  
  if (!linePrefix.startsWith('@')) return null;
  if (linePrefix.contains(RegExp(r'\s'))) return null; // No spaces allowed
  
  return _SkillMentionGuideQuery(
    query: linePrefix.substring(1).toLowerCase(),
    start: lineStart,
    end: cursor,
  );
}

// When a skill is selected:
void _insertSkillMention(_SkillMentionGuideQuery mention, SkillCatalogEntry skill) {
  final token = '@${skill.mentionName} '; // e.g., "@code-review "
  final next = text.replaceRange(start, end, token);
  controller.value = TextEditingValue(
    text: next,
    selection: TextSelection.collapsed(offset: start + token.length),
  );
  onAddSkillToChat(skill); // Add skill to active skills list
}
```

**Active skills display:**
- Active skills shown as badges above the composer (`SkillStackBadges`)
- Each badge shows skill name with a dismiss button (×)
- Clicking × removes the skill from the active stack

---

## 14. Workflow Mode Prefixes

### Taste-Code Unique Feature:

When in special modes, the text input shows a colored prefix label:

```dart
// In _ComposerTextInput build method:
if (skillPrefixMode) ...[
  Padding(
    padding: EdgeInsets.only(top: mobileLayout ? 7 : 0),
    child: Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: skillPrefixColor.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(999), // Pill shape
        border: Border.all(color: skillPrefixColor.withValues(alpha: 0.22)),
      ),
      child: Text(
        skillPrefixLabel, // e.g., "plan:", "AutoByTaste:", "skill:"
        style: TextStyle(
          color: skillPrefixColor,
          fontSize: 11,
          fontWeight: tcAppStrongFontWeight,
        ),
      ),
    ),
  ),
  SizedBox(width: 8),
],
```

**Mode colors:**
- **Plan mode**: Blue accent (`tcBlue` = `#7dd3fc`) → shows "plan:"
- **AutoByTaste mode**: Purple accent → shows "AutoByTaste:"
- **Plugin MCP mode**: Green accent → shows "mcp connect:"
- **Feature Manager mode**: Orange accent → shows "feature manager:"
- **Skill mode** (default): Yellow accent → shows "skill:"

---

## 15. Implementation Checklist for Reference Updates

If you want to update taste-code's chat composer using Open WebUI as a reference, here's what to consider:

### ✅ Already Matched:
- [x] Container shape (`rounded-3xl` / `BorderRadius.circular(24)`)
- [x] Glassmorphism effect (`BackdropFilter` with blur)
- [x] Max width constraint (980px)
- [x] Center alignment
- [x] Attachment strip above text input
- [x] Footer toolbar layout (left/right groups)
- [x] Send button disabled state logic
- [x] Stop button conditional display

### 🔄 Potential Enhancements from Open WebUI:
- [ ] **Rich text editing** - Add TipTap or similar for markdown formatting
- [ ] **Auto-resize textarea** - Currently uses min/max lines; could add dynamic height
- [ ] **AI autocomplete** - Already partially implemented (`generateAutoCompletion` callback)
- [ ] **Formatting toolbar** - Optional: add bold/italic/code buttons above text input
- [ ] **Keyboard shortcuts** - Currently all Enter variants submit; could make configurable like Open WebUI's `ctrlEnterToSend`
- [ ] **File size limits** - Add validation for max file count/size (Open WebUI has `$config?.file?.max_count`)
- [ ] **Clipboard paste handling** - Detect large text pastes and convert to files

### 🎨 Visual Tweaks:
- [ ] **Send button color** - Currently uses red/pink; Open WebUI uses black/white. Could add theme option.
- [ ] **Active tool/skill badges** - Uses yellow accent; Open WebUI uses sky blue (`#0ea5e9`). Could align colors.
- [ ] **Quick actions row** - Currently empty in taste-code; could populate with common prompts

---

## 16. Key Takeaways

### What to Keep from Taste-Code:
1. **Native Flutter performance** - No heavy rich-text editor dependency unless needed
2. **Custom palette system** - Well-designed dark/light mode support
3. **Workflow modes** - Unique feature that adds context-aware prefixes
4. **Skill mention system** - Clean `@mention` implementation with active skill badges
5. **Context window indicator** - Visual progress circle with color coding

### What to Borrow from Open WebUI:
1. **Configurable Enter behavior** - Let users choose between "Enter=send" vs "Shift+Enter=newline"
2. **Rich text formatting** - If markdown support is needed for LLM prompts
3. **Auto-resize textarea** - More dynamic height adjustment
4. **File paste handling** - Convert large pasted text to files automatically
5. **Command palette design** - The slash command popup UI pattern

### Recommended Approach:
- **Keep taste-code's simple `TextField`** unless rich text is explicitly required
- **Add configurable keyboard shortcuts** (Enter vs Ctrl+Enter to send)
- **Enhance file handling** with size/count limits and better paste detection
- **Maintain the existing color scheme** - it's well-designed for both dark/light modes
- **Consider adding a formatting toolbar** if users want bold/italic/code in prompts

---

## Appendix: Complete Color Reference

### Dark Mode Palette (Default):

```dart
// Backgrounds
appBackground: #080a0f    // Deepest background
surface: #090b10          // Panel surfaces  
conversationBackground: #000000     // Chat area
sidebarBackground: #05070b          // Sidebar

// Content
text: #f2f4f8             // Primary text (off-white)
conversationText: #d6dce7 // Secondary text
muted: #a8b0c0            // Placeholder/muted text
softGrey: #242b3a         // Soft backgrounds

// Borders/Lines
line: #3b4352             // All borders/dividers

// Accents
blue: #7dd3fc             // Primary accent (links, active states)
green: #83d982            // Success, positive actions
red: #ff6b8a              // Danger, send button, errors
yellow: #f0d35a           // Warnings, highlights, selected states

// Special
userPromptBackground: #1e2533     // User message bubbles
```

### Light Mode Palette:

```dart
appBackground: #ffffff          // White background
surface: #ffffff                // White panels
conversationBackground: #ffffff // White chat area
sidebarBackground: #eef1f4      // Light gray sidebar

text: #111111                   // Dark text
conversationText: #111111       // Dark secondary text  
muted: #4b5563                  // Muted/placeholder
softGrey: #e7ebf0               // Soft backgrounds

line: #d4d9df                   // Light borders
blue: #2563eb                   // Primary accent (deeper blue)
green: #0f9f6e                  // Green accent
red: #dc4661                    // Red/pink accent
yellow: #b7791f                 // Yellow/brown accent

userPromptBackground: #eef1f4   // Light gray user bubbles
```

---

*Document generated from analysis of:*
- *Open WebUI: `src/lib/components/chat/MessageInput.svelte` (2,157 lines)*
- *Open WebUI: `src/lib/components/common/RichTextInput.svelte` (1,338 lines)*
- *Taste-Code: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`*
- *Taste-Code: `clients/flutter/tastecode_ui/lib/src/components/composer_input.dart`*
- *Taste-Code: `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart`*
- *Taste-Code: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart`*

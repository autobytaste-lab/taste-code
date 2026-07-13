# Chat Input Style Design

**Date**: 2026-07-13
**Status**: Approved
**Component**: `_ComposerTextInput` in `composer_input.dart`

## Overview

Remove the background color from the chat input text field to create a borderless, minimal input experience. The input remains inside the existing glass-morphism container which provides sufficient visual separation from the chat history.

## Architecture

### Current Structure

```
_Composer (centered container, max-width 980px)
  └── ClipRRect (border-radius 24)
      └── BackdropFilter (blur 4px)
          └── DecoratedBox (translucent background fill)
              └── Padding (14, 11, 12, 10)
                  └── Column
                      ├── [Attachments or DropHint]
                      ├── _ComposerTextInput  ← CHANGE HERE
                      │   └── Container (decorated with background color)
                      │       └── TextField (border: InputBorder.none)
                      ├── _ComposerQuickActions
                      └── _ComposerFooter
```

**File**: `clients/flutter/tastecode_ui/lib/src/components/composer/composer_input.dart`

### Change Scope

**Single file modified**: `composer_input.dart`

**Key change**: Remove the background color from `inputDecoration()` method.

## Design Details

### Before

```dart
BoxDecoration inputDecoration() {
  return BoxDecoration(
    borderRadius: BorderRadius.circular(20),
    color: _tcComposerPromptFillColor(palette),  // Has background color
  );
}
```

### After

```dart
BoxDecoration inputDecoration() {
  return BoxDecoration(
    borderRadius: BorderRadius.circular(20),
    // color removed - transparent/no background
  );
}
```

### Visual Result

**Desktop Layout**:
- Input area is transparent inside the glass container
- Text appears on the glass panel background
- Outer container still provides visual separation via blur effect
- No border, no fill — truly minimal

**Mobile Layout**:
- Same change applies to the text field area
- Attach button remains on the left
- Send button remains on the right
- Text remains transparent-background

### Affected Components

1. **`_ComposerTextInput`**: The main text input widget
   - `inputDecoration()` method: Remove color
   - `TextField` widget: No changes needed (already has `border: InputBorder.none`)
   - Layout structure: No changes

2. **Related widgets** (no changes):
   - `_VoiceComposerLiveStatus`: Positioned above TextField, unaffected
   - Skill prefix badge: Has its own decoration, unaffected
   - Attachments strip: Positioned above input, unaffected

### Edge Cases Handled

1. **Dark mode contrast**: The glass container provides its own background fill, so text contrast is maintained.

2. **Focus state**: No focus border change — remains borderless for consistency with the minimal aesthetic.

3. **Multi-line input**: No layout changes, just visual simplification.

4. **Attachments displayed**: When files are attached, they appear above the input. No change to this behavior.

5. **Voice status**: The voice recording status indicator appears above the input. No change.

6. **Skill prefix mode**: When in plan/, AutoByTaste:, etc. modes, the colored prefix badge is unaffected.

## Implementation Approach

**Recommended**: Minimal change approach — just remove the `color` property from `inputDecoration()`.

**Alternative considered**: Add a subtle 1px outline. Rejected because the user specifically requested "no border".

## Testing Checklist

- [ ] Light mode: Text visible on glass background
- [ ] Dark mode: Text visible on glass background
- [ ] Short text input: No layout shifts
- [ ] Long text input (multi-line): No layout shifts
- [ ] With attachments: Attachments still visible above input
- [ ] With voice status: Status indicator still visible
- [ ] Mobile layout: Attach button left, send button right, no background
- [ ] Focus state: Input still usable when focused
- [ ] Placeholder text: Hint text visible with proper contrast
- [ ] Keyboard dismiss/show (mobile): No visual artifacts

## Success Criteria

- [x] Input field has no background color
- [x] Input field has no border
- [x] Input matches chat composer style (already borderless inside glass container)
- [x] Attach button on the left (mobile)
- [x] Send button on the right (mobile)
- [x] Full width input (already the case via Expanded widget)
- [x] Works in both light and dark mode
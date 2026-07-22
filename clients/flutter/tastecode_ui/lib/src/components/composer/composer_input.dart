// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ComposerTextInput extends StatelessWidget {
  const _ComposerTextInput({
    required this.controller,
    required this.focusNode,
    required this.mobileLayout,
    required this.uiMode,
    required this.voiceComposerStatus,
    required this.voiceRecording,
    required this.voiceTranscribing,
    required this.onPasteImage,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool mobileLayout;
  final TasteCodeUIMode uiMode;
  final String voiceComposerStatus;
  final bool voiceRecording;
  final bool voiceTranscribing;
  final Future<bool> Function() onPasteImage;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final planMode = uiMode == TasteCodeUIMode.plan;
    final autoByTasteMode = uiMode == TasteCodeUIMode.AutoByTaste;
    final pluginMcpMode = uiMode == TasteCodeUIMode.pluginMcp;
    final featureManagerMode = uiMode == TasteCodeUIMode.featureManager;
    final mcpConnectMode = uiMode == TasteCodeUIMode.mcpConnect;
    final skillPrefixMode = planMode ||
        autoByTasteMode ||
        pluginMcpMode ||
        featureManagerMode ||
        mcpConnectMode;
    final skillPrefixColor = _workflowModeColor(uiMode);
    final skillPrefixLabel = planMode
        ? 'plan:'
        : autoByTasteMode
            ? 'AutoByTaste:'
            : mcpConnectMode
                ? 'mcp connect:'
                : featureManagerMode
                    ? 'feature manager:'
                    : 'skill:';
    final palette = context.tcPalette;
    final plainTextColor =
        palette.darkPanels ? palette.text : palette.neutralActive;
    final inputStyle = DefaultTextStyle.of(context).style.copyWith(
          color: plainTextColor,
          fontSize: mobileLayout ? 14 : null,
          fontWeight: tcAppFontWeight,
        );
    final normalizedVoiceComposerStatus = voiceComposerStatus.trim();
    final showVoiceComposerStatus = normalizedVoiceComposerStatus.isNotEmpty ||
        voiceRecording ||
        voiceTranscribing;

    // Open WebUI-inspired input: borderless rounded field matching the
    // composer background, full-width, no border.
    BoxDecoration inputDecoration() {
      return BoxDecoration(
        color: Colors.black,
        borderRadius: BorderRadius.circular(20),
      );
    }

    return Shortcuts(
      shortcuts: const <ShortcutActivator, Intent>{
        SingleActivator(LogicalKeyboardKey.enter): ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, meta: true): ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, control: true):
            ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, shift: true):
            ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.keyV, meta: true):
            PasteTextIntent(SelectionChangedCause.keyboard),
        SingleActivator(LogicalKeyboardKey.keyV, control: true):
            PasteTextIntent(SelectionChangedCause.keyboard),
      },
      child: Actions(
        actions: <Type, Action<Intent>>{
          ActivateIntent: CallbackAction<Intent>(
            onInvoke: (_) {
              onSubmit();
              return null;
            },
          ),
          PasteTextIntent: CallbackAction<PasteTextIntent>(
            onInvoke: (intent) {
              unawaited(() async {
                final pastedImage = await onPasteImage();
                if (!pastedImage) {
                  await _pasteClipboardText(controller);
                }
              }());
              return null;
            },
          ),
        },
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (skillPrefixMode) ...[
              Padding(
                padding: EdgeInsets.only(top: mobileLayout ? 7 : 0),
                child: Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
                  decoration: BoxDecoration(
                    color: skillPrefixColor.withValues(alpha: 0.10),
                    borderRadius: BorderRadius.circular(999),
                    border: Border.all(
                      color: skillPrefixColor.withValues(alpha: 0.22),
                    ),
                  ),
                  child: Text(
                    skillPrefixLabel,
                    style: TextStyle(
                      color: skillPrefixColor,
                      fontSize: 11,
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 8),
            ],
            Expanded(
              child: Container(
                decoration: inputDecoration(),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (showVoiceComposerStatus) ...[
                      _VoiceComposerLiveStatus(
                        status: normalizedVoiceComposerStatus.isEmpty
                            ? (voiceTranscribing
                                ? 'Transcribing voice into composer…'
                                : 'Listening…')
                            : normalizedVoiceComposerStatus,
                        processing: voiceTranscribing,
                      ),
                    ],
                    TextField(
                      controller: controller,
                      focusNode: focusNode,
                      minLines: mobileLayout ? 4 : 3,
                      maxLines: mobileLayout ? 12 : 10,
                      cursorColor:
                          palette.darkPanels ? Colors.white : Colors.black,
                      keyboardType: TextInputType.multiline,
                      textInputAction: mobileLayout
                          ? TextInputAction.send
                          : TextInputAction.newline,
                      style: inputStyle,
                      decoration: InputDecoration(
                        hintText: planMode
                            ? 'Describe what to research and plan before coding'
                            : autoByTasteMode
                                ? 'Describe what AutoByTaste should help with'
                                : pluginMcpMode
                                    ? 'Describe the plugin or MCP integration'
                                    : featureManagerMode
                                        ? 'Describe the feature, acceptance criteria, or release scope'
                                        : mcpConnectMode
                                            ? 'MCP Connect: paste a GitHub repository URL or remote MCP server docs URL'
                                            : mobileLayout
                                                ? 'Ask TasteCode'
                                                : 'Ask for follow-up changes or drop files',
                        hintStyle: TextStyle(
                          color: palette.darkPanels
                              ? palette.muted
                              : palette.neutralTertiary,
                        ),
                        border: InputBorder.none,
                        enabledBorder: InputBorder.none,
                        focusedBorder: InputBorder.none,
                        disabledBorder: InputBorder.none,
                        errorBorder: InputBorder.none,
                        isDense: true,
                        contentPadding: EdgeInsets.fromLTRB(
                          12,
                          mobileLayout ? 8 : 7,
                          12,
                          mobileLayout ? 8 : 7,
                        ),
                      ),
                      onSubmitted: (_) => onSubmit(),
                      onChanged: (value) {
                        if (!mobileLayout || !value.endsWith('\n')) {
                          return;
                        }
                        final next = value.replaceFirst(RegExp(r'\n+$'), '');
                        controller.value = TextEditingValue(
                          text: next,
                          selection:
                              TextSelection.collapsed(offset: next.length),
                        );
                        onSubmit();
                      },
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

Future<void> _pasteClipboardText(TextEditingController controller) async {
  final data = await Clipboard.getData(Clipboard.kTextPlain);
  final pastedText = data?.text;
  if (pastedText == null || pastedText.isEmpty) {
    return;
  }

  final value = controller.value;
  final text = value.text;
  final selection = value.selection;
  final replacementRange = selection.isValid
      ? TextRange(
          start: math.max(0, math.min(selection.start, text.length)),
          end: math.max(0, math.min(selection.end, text.length)),
        )
      : TextRange.collapsed(text.length);
  final start = math.min(replacementRange.start, replacementRange.end);
  final end = math.max(replacementRange.start, replacementRange.end);
  final nextText = text.replaceRange(start, end, pastedText);
  final cursorOffset = start + pastedText.length;

  controller.value = TextEditingValue(
    text: nextText,
    selection: TextSelection.collapsed(offset: cursorOffset),
  );
}

class _VoiceComposerLiveStatus extends StatelessWidget {
  const _VoiceComposerLiveStatus({
    required this.status,
    required this.processing,
  });

  final String status;
  final bool processing;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final accent = processing ? palette.selectedBorder : tcRed;
    return Padding(
      padding: const EdgeInsets.fromLTRB(10, 8, 10, 0),
      child: Row(
        children: [
          Container(
            width: 7,
            height: 7,
            decoration: BoxDecoration(
              color: accent,
              shape: BoxShape.circle,
              boxShadow: [
                BoxShadow(
                  color: accent.withValues(alpha: 0.35),
                  blurRadius: 8,
                  spreadRadius: 1,
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              status,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: palette.muted,
                fontSize: 11.5,
                fontWeight: tcAppStrongFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _MobileQuickActionScroller extends StatelessWidget {
  const _MobileQuickActionScroller({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = <(String, String)>[];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final action in actions) ...[
            InkWell(
              borderRadius: BorderRadius.circular(999),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Container(
                padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
                decoration: BoxDecoration(
                  color: context.tcPalette.darkPanels
                      ? Colors.white.withValues(alpha: 0.06)
                      : Colors.black.withValues(alpha: 0.045),
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(
                    color: context.tcPalette.line.withValues(alpha: 0.42),
                  ),
                ),
                child: Text(
                  action.$1,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 10.5,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ),
            const SizedBox(width: 6),
          ],
        ],
      ),
    );
  }
}

class _MobileAttachSkillMenu extends StatelessWidget {
  const _MobileAttachSkillMenu({
    required this.busy,
    required this.attachments,
    required this.skills,
    required this.activeSkills,
    required this.loading,
    required this.onPickAttachments,
    required this.onOpenPlugins,
    required this.onRefreshSkills,
    required this.onAddSkill,
    required this.onPickVoiceAudio,
    required this.voiceRecording,
    required this.voiceTranscribing,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final List<SkillCatalogEntry> skills;
  final List<ActiveSkillRef> activeSkills;
  final bool loading;
  final VoidCallback onPickAttachments;
  final VoidCallback onOpenPlugins;
  final Future<void> Function() onRefreshSkills;
  final ValueChanged<SkillCatalogEntry> onAddSkill;
  final VoidCallback onPickVoiceAudio;
  final bool voiceRecording;
  final bool voiceTranscribing;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final activeIds = activeSkills.map((skill) => skill.id).toSet();
    final availableSkills = skills
        .where((skill) =>
            skill.id.trim().isNotEmpty && !activeIds.contains(skill.id))
        .toList()
      ..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
    final selected = attachments.isNotEmpty || activeSkills.isNotEmpty;
    final selectedColor = palette.darkPanels ? palette.green : palette.text;
    final isRecordingOrTranscribing = voiceRecording || voiceTranscribing;
    return PopupMenuButton<_SkillPickerAction>(
      tooltip: busy
          ? 'Attach files, plugins, or skills to the next queued message'
          : 'Attach files, plugins, or skills',
      color: context.tcPalette.surface,
      onOpened: () {
        if (!loading && skills.isEmpty) {
          unawaited(onRefreshSkills());
        }
      },
      onSelected: (action) {
        switch (action.kind) {
          case _SkillPickerActionKind.attachFile:
            onPickAttachments();
          case _SkillPickerActionKind.openMarketplace:
            onOpenPlugins();
          case _SkillPickerActionKind.refreshSkills:
            unawaited(onRefreshSkills());
          case _SkillPickerActionKind.addSkill:
            final skill = action.skill;
            if (skill != null) {
              onAddSkill(skill);
            }
          case _SkillPickerActionKind.pickVoice:
            if (!voiceTranscribing) {
              onPickVoiceAudio();
            }
        }
      },
      itemBuilder: (context) => [
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.attachFile(),
          child: Row(
            children: [
              Icon(Icons.attach_file, color: context.tcPalette.text, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  busy
                      ? 'Attach image or file to queued message'
                      : 'Attach image or file',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
        ),
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.pickVoice(),
          child: Row(
            children: [
              Icon(
                isRecordingOrTranscribing
                    ? Icons.stop_circle
                    : Icons.mic_none_outlined,
                color: context.tcPalette.text,
                size: 18,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  isRecordingOrTranscribing
                      ? 'Stop recording'
                      : voiceTranscribing
                          ? 'Processing voice…'
                          : 'Record voice',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
        ),
        const PopupMenuDivider(),
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.openMarketplace(),
          child: Row(
            children: [
              Icon(Icons.extension_outlined,
                  color: context.tcPalette.text, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  'Browse plugins & skills',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
        ),
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.refreshSkills(),
          child: Row(
            children: [
              Icon(
                loading ? Icons.sync : Icons.refresh,
                color: context.tcPalette.muted,
                size: 18,
              ),
              const SizedBox(width: 10),
              Text(
                loading ? 'Loading skills…' : 'Refresh skill list',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
        ),
        const PopupMenuDivider(),
        if (availableSkills.isEmpty)
          PopupMenuItem<_SkillPickerAction>(
            enabled: false,
            child: Text(
              loading
                  ? 'Loading available skills…'
                  : activeSkills.isEmpty
                      ? 'No skills found yet'
                      : 'All loaded skills are already active',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          )
        else
          for (final skill in availableSkills.take(12))
            PopupMenuItem<_SkillPickerAction>(
              value: _SkillPickerAction.addSkill(skill),
              child: Row(
                children: [
                  Icon(Icons.school_outlined,
                      color: context.tcPalette.text, size: 18),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          skill.name.trim().isEmpty ? skill.slug : skill.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 13,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        Text(
                          skill.sourceLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 11),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
      ],
      child: Container(
        width: 28,
        height: 28,
        decoration: _tcNeoKeyDecoration(
          palette: palette,
          selected: selected || isRecordingOrTranscribing,
          selectedColor: isRecordingOrTranscribing
              ? (palette.darkPanels ? palette.green : palette.text)
              : selectedColor,
        ),
        child: Icon(
          activeSkills.isNotEmpty
              ? Icons.extension_outlined
              : voiceRecording || voiceTranscribing
                  ? Icons.stop_circle_outlined
                  : Icons.add,
          color: isRecordingOrTranscribing
              ? (palette.darkPanels ? palette.green : palette.text)
              : selected
                  ? selectedColor
                  : palette.muted,
          size: 15,
        ),
      ),
    );
  }
}

class _MobileComposerIconButton extends StatelessWidget {
  const _MobileComposerIconButton({
    required this.tooltip,
    required this.icon,
    required this.onTap,
    this.selected = false,
    this.selectedColor = tcYellow,
    this.selectedBackground = const Color(0x22f0d35a),
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onTap;
  final bool selected;
  final Color selectedColor;
  final Color selectedBackground;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onTap,
        child: Container(
          width: 28,
          height: 28,
          decoration: _tcNeoKeyDecoration(
            palette: context.tcPalette,
            selected: selected,
            selectedColor: selectedColor,
            selectedBackground: selectedBackground,
          ),
          child: Icon(
            icon,
            color: selected ? selectedColor : context.tcPalette.muted,
            size: 15,
          ),
        ),
      ),
    );
  }
}

class _MobileComposerSendButton extends StatelessWidget {
  const _MobileComposerSendButton({
    required this.busy,
    required this.hasText,
    required this.onSubmit,
  });

  final bool busy;
  final bool hasText;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;

    // Open WebUI-inspired circular send button: neutral active fill,
    // muted disabled fill, and inverse icon color. Busy still queues.
    final canSend = hasText || busy;
    final bgColor = canSend
        ? (palette.darkPanels ? Colors.white : Colors.black)
        : (palette.darkPanels
            ? Colors.white.withValues(alpha: 0.12)
            : Colors.black.withValues(alpha: 0.10));
    final iconColor = canSend
        ? (palette.darkPanels ? Colors.black : Colors.white)
        : (palette.darkPanels
            ? Colors.white.withValues(alpha: 0.38)
            : Colors.black.withValues(alpha: 0.32));

    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: canSend ? onSubmit : null,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: bgColor,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 18,
            color: iconColor,
          ),
        ),
      ),
    );
  }
}

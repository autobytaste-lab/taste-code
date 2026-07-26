// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderModelsView on _ProviderSettingsPanelState {
  Widget _buildModelHeader(int count) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 980;
        final title = Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              'Model List',
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 14,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(width: 8),
            Text(
              '$count models available',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
        );
        final actions = Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox(
              width: compact ? 170 : 220,
              height: 28,
              child: TextField(
                controller: _modelSearchController,
                style: TextStyle(color: context.tcPalette.text, fontSize: 11),
                cursorColor: context.tcPalette.text,
                decoration: InputDecoration(
                  isDense: true,
                  filled: true,
                  fillColor: context.tcPalette.softGrey,
                  prefixIcon: Icon(Icons.search,
                      size: 14, color: context.tcPalette.muted),
                  prefixIconConstraints:
                      const BoxConstraints(minWidth: 30, minHeight: 28),
                  hintText: 'Search Models...',
                  hintStyle:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  contentPadding: const EdgeInsets.symmetric(vertical: 0),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(7),
                    borderSide: BorderSide.none,
                  ),
                ),
                onChanged: (_) => _setProviderState(() {}),
              ),
            ),
            const SizedBox(width: 8),
            _ProviderActionButton(
              tooltip: _fetchingModels ? 'Fetching models' : 'Fetch models',
              icon: _fetchingModels ? Icons.hourglass_empty : Icons.sync,
              label: compact ? '' : 'Fetch models',
              onPressed: (widget.disabled || !widget.canEditProviders || widget.saving || _fetchingModels)
                  ? null
                  : () => unawaited(_fetchProviderModels()),
            ),
            _ProviderActionButton(
              tooltip: widget.canEditProviders ? 'Add model' : 'No permission to add models',
              icon: Icons.add,
              onPressed:
                  (widget.disabled || !widget.canEditProviders || widget.saving) ? null : _showAddModelDialog,
            ),
            const _ProviderActionButton(
              tooltip: 'More model actions',
              icon: Icons.more_vert,
              onPressed: null,
            ),
          ],
        );
        if (compact) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              title,
              const SizedBox(height: 8),
              actions,
            ],
          );
        }
        return Row(
          children: [
            title,
            const Spacer(),
            actions,
          ],
        );
      },
    );
  }

  Widget _buildModelTabs(int count) {
    return Row(
      children: [
        _ProviderModelTab(
          icon: Icons.grid_view_rounded,
          label: 'All ($count)',
          selected: _modelFilter == 'all',
          onTap: () => _setProviderState(() => _modelFilter = 'all'),
        ),
        const SizedBox(width: 18),
        _ProviderModelTab(
          icon: Icons.chat_bubble_outline,
          label: 'Chat ($count)',
          selected: _modelFilter == 'chat',
          onTap: () => _setProviderState(() => _modelFilter = 'chat'),
        ),
        const Spacer(),
        Icon(Icons.visibility_outlined,
            size: 15, color: context.tcPalette.muted),
        const SizedBox(width: 14),
        Icon(Icons.swap_vert, size: 16, color: context.tcPalette.muted),
      ],
    );
  }

  List<Widget> _buildModelGroups(List<_ProviderModelDraft> models) {
    final enabled = models.where((model) => model.enabled).toList();
    final disabled = models.where((model) => !model.enabled).toList();
    return [
      if (enabled.isNotEmpty) ...[
        const _ProviderGroupHeader(label: 'Enabled'),
        const SizedBox(height: 4),
        for (final model in enabled) _buildModelRow(model),
      ],
      if (disabled.isNotEmpty) ...[
        const SizedBox(height: 8),
        const _ProviderGroupHeader(label: 'Disabled'),
        const SizedBox(height: 4),
        for (final model in disabled) _buildModelRow(model),
      ],
    ];
  }

  Widget _buildModelRow(_ProviderModelDraft model) {
    final canEdit = !widget.disabled && widget.canEditProviders && !widget.saving;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Tooltip(
        message: canEdit
            ? 'Open model config'
            : !widget.canEditProviders
                ? 'Model config requires provider edit permissions'
                : 'Model config unavailable while settings are disabled',
        child: InkWell(
          key: ValueKey('provider-model-row-${model.id}'),
          borderRadius: BorderRadius.circular(10),
          onTap: canEdit ? () => unawaited(_showEditModelDialog(model)) : null,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
            child: Row(
              children: [
                const _ProviderModelAvatar(),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              _modelDisplayName(model.model),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontSize: 13,
                                fontWeight: tcAppFontWeight,
                              ),
                            ),
                          ),
                          const SizedBox(width: 7),
                          _ProviderModelIdChip(label: model.model),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Text(
                        _modelMetaText(model),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: Color(0xffa0a0a4),
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 10),
                const _ProviderFeatureChip(icon: Icons.visibility_outlined),
                const SizedBox(width: 4),
                const _ProviderFeatureChip(
                  icon: Icons.build_outlined,
                  color: Color(0xff144d58),
                  iconColor: Color(0xff7ce8ff),
                ),
                const SizedBox(width: 4),
                _ProviderTextBadge(label: _modelContextLabel(model)),
                const SizedBox(width: 6),
                Icon(Icons.tune, size: 15, color: context.tcPalette.muted),
                const SizedBox(width: 8),
                GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () {},
                  child: _ProviderCompactSwitch(
                    value: model.enabled,
                    onChanged: widget.disabled || widget.saving
                        ? null
                        : (value) => _setProviderState(() {
                              model.enabled = value;
                              _dirty = true;
                            }),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  List<_ProviderModelDraft> _filteredModels(String providerId) {
    final query = _modelSearchController.text.trim().toLowerCase();
    return _models.where((model) {
      if (model.providerId != providerId) {
        return false;
      }
      if (_modelFilter == 'chat' &&
          model.capabilities.isNotEmpty &&
          !model.capabilities.any((capability) =>
              capability.toLowerCase().contains('chat') ||
              capability.toLowerCase().contains('tool'))) {
        return false;
      }
      if (query.isNotEmpty &&
          !model.model.toLowerCase().contains(query) &&
          !model.id.toLowerCase().contains(query)) {
        return false;
      }
      return true;
    }).toList()
      ..sort((a, b) {
        if (a.enabled != b.enabled) {
          return a.enabled ? -1 : 1;
        }
        return a.model.compareTo(b.model);
      });
  }

  Widget _buildSaveFooter({String statusText = 'Unsaved provider changes'}) {
    return Container(
      padding: const EdgeInsets.fromLTRB(26, 10, 26, 12),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        border: Border(top: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        children: [
          if (_localError != null)
            Expanded(
              child: _SettingsInlineMessage(
                icon: Icons.error_outline,
                text: _localError!,
                color: tcRed,
                copyable: true,
              ),
            )
          else
            Expanded(
              child: Text(
                _dirty ? statusText : 'No unsaved changes',
                style: TextStyle(color: context.tcPalette.yellow, fontSize: 11),
              ),
            ),
          OutlinedButton.icon(
            onPressed: widget.disabled || widget.saving || !_dirty
                ? null
                : () {
                    _setProviderState(
                        () => _reloadDrafts(selectPreferred: false));
                  },
            style: OutlinedButton.styleFrom(
              minimumSize: const Size(0, 30),
              padding: const EdgeInsets.symmetric(horizontal: 14),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              visualDensity: VisualDensity.compact,
              textStyle: const TextStyle(
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            icon: const Icon(Icons.restore, size: 13),
            label: const Text('Revert'),
          ),
          const SizedBox(width: 8),
          FilledButton.icon(
            onPressed:
                widget.disabled || widget.saving || !_dirty ? null : _save,
            style: FilledButton.styleFrom(
              minimumSize: const Size(0, 30),
              padding: const EdgeInsets.symmetric(horizontal: 16),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              visualDensity: VisualDensity.compact,
              textStyle: const TextStyle(
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            icon: Icon(
              widget.saving ? Icons.hourglass_empty : Icons.save_outlined,
              size: 13,
            ),
            label: Text(widget.saving ? 'Saving...' : 'Save providers'),
          ),
        ],
      ),
    );
  }

  String _providerSecretLabel(_ProviderDraft provider) {
    if (provider.secretConfigured) {
      final source = provider.secretSource.trim();
      return source.isEmpty
          ? 'Saved key configured.'
          : 'Saved key via $source.';
    }
    if (provider.auth == 'none' || provider.auth == 'oauth') {
      return 'No API key required for this auth mode.';
    }
    return 'No key configured yet.';
  }
}

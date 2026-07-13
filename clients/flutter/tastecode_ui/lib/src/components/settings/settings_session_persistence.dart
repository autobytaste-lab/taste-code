// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogSessionPersistence on _SettingsDialogState {
  Widget _buildSessionPersistenceSettingsSection() {
    final status = _sessionPersistenceStatus;
    final busy = _sessionPersistenceLoading || _sessionPersistenceRunning;
    final error = _sessionPersistenceError?.trim() ?? '';
    final last = _sessionPersistenceLastResult;
    return _SettingsSection(
      title: 'Session persistence',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.storage_outlined,
                  color: context.tcPalette.text, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  status == null
                      ? 'Status not loaded'
                      : 'Backend: ${status.backend}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (busy)
                const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
            ],
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SettingsMetaPill(
                label: 'JSONL ${status?.jsonlSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: 'SQLite ${status?.sqliteSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: status?.postgresConfigured == true
                    ? 'Postgres env set'
                    : 'Postgres env missing',
              ),
            ],
          ),
          if ((status?.sqlitePath.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 10),
            _settingsInfoRow('SQLite', status!.sqlitePath),
          ],
          if ((status?.workspaceRoot.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 6),
            _settingsInfoRow('Workspace', status!.workspaceRoot),
          ],
          if (last != null) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.check_circle_outline,
              text:
                  '${last.imported} imported, ${last.skipped} skipped (${last.from} -> ${last.to}).',
              color: tcGreen,
            ),
          ],
          if (error.isNotEmpty) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: error,
              color: tcRed,
            ),
          ] else if (status?.hasError == true) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: firstNonEmpty([
                status!.activeError,
                status.jsonlError,
                status.sqliteError,
              ]),
              color: tcRed,
            ),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: busy ? null : _refreshSessionPersistenceStatus,
                icon: Icon(
                  _sessionPersistenceLoading
                      ? Icons.hourglass_empty
                      : Icons.refresh,
                  size: 14,
                ),
                label: const Text('Refresh'),
                style: _miniOutlinedButtonStyle(),
              ),
              FilledButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionMigrateJSONLToSQLite,
                        ),
                icon: const Icon(Icons.move_to_inbox_outlined, size: 14),
                label: const Text('Migrate to SQLite'),
                style: _miniButtonStyle(),
              ),
              OutlinedButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionRestoreSQLiteToJSONL,
                        ),
                icon: const Icon(Icons.restore_page_outlined, size: 14),
                label: const Text('Restore JSONL'),
                style: _miniOutlinedButtonStyle(),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _settingsInfoRow(String label, String value) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 76,
          child: Text(
            label,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10.5),
          ),
        ),
        Expanded(
          child: Text(
            value,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
                color: context.tcPalette.text, fontSize: 11, height: 1.25),
          ),
        ),
      ],
    );
  }
}

// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogRemoteActions on _SettingsDialogState {
  Future<void> _reloadSettings() async {
    _setSettingsState(() {
      _saving = true;
      _error = null;
    });
    try {
      final settings = await widget.onReload();
      if (!mounted) return;
      if (settings == null) {
        _setSettingsState(() {
          _error = 'Settings reload failed.';
        });
        return;
      }
      _setSettingsState(() {
        _replaceSettingsForm(settings);
      });
    } finally {
      if (mounted) {
        _setSettingsState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _refreshTailnetStatus() async {
    _setSettingsState(() {
      _tailnetStatusLoading = true;
      _tailnetError = null;
    });
    try {
      final status = await widget.onFetchTailnetStatus();
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        _setSettingsState(() => _tailnetStatusLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetInventory() async {
    _setSettingsState(() {
      _tailnetInventoryLoading = true;
      _tailnetError = null;
    });
    try {
      final devicesFuture = widget.onFetchTailnetDevices();
      final usersFuture = widget.onFetchTailnetUsers();
      final devices = await devicesFuture;
      final users = await usersFuture;
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetDevices = devices;
        _tailnetUsers = users;
      });
    } catch (error) {
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        _setSettingsState(() => _tailnetInventoryLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetPolicyPreview() async {
    _setSettingsState(() {
      _tailnetPolicyLoading = true;
      _tailnetError = null;
    });
    try {
      final preview = await widget.onFetchTailnetPolicyPreview();
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetPolicyPreview = preview;
      });
    } catch (error) {
      if (!mounted) return;
      _setSettingsState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        _setSettingsState(() => _tailnetPolicyLoading = false);
      }
    }
  }

  Future<void> _refreshSessionPersistenceStatus() async {
    _setSettingsState(() {
      _sessionPersistenceLoading = true;
      _sessionPersistenceError = null;
    });
    try {
      final status = await widget.onFetchSessionPersistence();
      if (!mounted) return;
      _setSettingsState(() {
        _sessionPersistenceStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      _setSettingsState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        _setSettingsState(() => _sessionPersistenceLoading = false);
      }
    }
  }

  Future<void> _runSessionPersistenceAction(String action) async {
    _setSettingsState(() {
      _sessionPersistenceRunning = true;
      _sessionPersistenceError = null;
      _sessionPersistenceLastResult = null;
    });
    try {
      final result = await widget.onRunSessionPersistenceAction(action);
      if (!mounted) return;
      _setSettingsState(() {
        _sessionPersistenceLastResult = result;
        _sessionPersistenceStatus = result.status;
      });
    } catch (error) {
      if (!mounted) return;
      _setSettingsState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        _setSettingsState(() => _sessionPersistenceRunning = false);
      }
    }
  }
}

// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../design/tokens.dart';
import '../../services/google_workspace_oauth_service.dart';

/// Configuration dialog for Google Workspace OAuth settings.
///
/// This dialog allows users to configure their Google OAuth credentials
/// and test the connection.
class GoogleWorkspaceOAuthConfigDialog extends StatefulWidget {
  const GoogleWorkspaceOAuthConfigDialog({super.key});

  @override
  State<GoogleWorkspaceOAuthConfigDialog> createState() =>
      _GoogleWorkspaceOAuthConfigDialogState();
}

class _GoogleWorkspaceOAuthConfigDialogState
    extends State<GoogleWorkspaceOAuthConfigDialog> {
  final _clientIdController = TextEditingController();
  final _clientSecretController = TextEditingController();
  final _baseUrlController = TextEditingController();

  bool _saving = false;
  bool _testLoading = false;
  String? _testResult;

  String _savedClientId = '';
  String _savedClientSecret = '';
  String _savedBaseUrl = '';

  @override
  void initState() {
    super.initState();
    _loadSavedConfig();
  }

  @override
  void dispose() {
    _clientIdController.dispose();
    _clientSecretController.dispose();
    _baseUrlController.dispose();
    super.dispose();
  }

  Future<void> _loadSavedConfig() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      setState(() {
        _savedClientId = prefs.getString('google_oauth_client_id') ?? '';
        _savedClientSecret =
            prefs.getString('google_oauth_client_secret') ?? '';
        _savedBaseUrl = prefs.getString('google_oauth_base_url') ?? '';
        _clientIdController.text = _savedClientId;
        _clientSecretController.text = _savedClientSecret;
        _baseUrlController.text = _savedBaseUrl;
      });
    } catch (_) {}
  }

  Future<void> _saveConfig() async {
    if (_saving) return;
    setState(() => _saving = true);
    try {
      final clientId = _clientIdController.text.trim();
      final clientSecret = _clientSecretController.text.trim();
      final baseUrl = _baseUrlController.text.trim();

      if (clientId.isEmpty) {
        setState(() => _testResult = 'Client ID is required');
        return;
      }

      final prefs = await SharedPreferences.getInstance();
      await prefs.setString('google_oauth_client_id', clientId);
      await prefs.setString('google_oauth_client_secret', clientSecret);
      await prefs.setString('google_oauth_base_url', baseUrl);

      setState(() {
        _savedClientId = clientId;
        _savedClientSecret = clientSecret;
        _savedBaseUrl = baseUrl;
        _testResult = 'Configuration saved successfully';
      });

      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: const Text('Configuration saved successfully'),
            backgroundColor: context.tcPalette.green,
            behavior: SnackBarBehavior.floating,
          ),
        );
      }
    } catch (e) {
      setState(() => _testResult = 'Failed to save: $e');
    } finally {
      setState(() => _saving = false);
    }
  }

  Future<void> _testConnection() async {
    if (_testLoading) return;
    setState(() {
      _testLoading = true;
      _testResult = null;
    });

    try {
      final baseUrl = _baseUrlController.text.trim().isEmpty
          ? ''
          : _baseUrlController.text.trim();
      final clientId = _clientIdController.text.trim();
      final clientSecret = _clientSecretController.text.trim();

      if (clientId.isEmpty) {
        setState(() => _testResult = 'Please enter a Client ID');
        return;
      }

      final service = GoogleWorkspaceOAuthService(
        apiBaseUrl: baseUrl,
        clientId: clientId,
        clientSecret: clientSecret,
      );

      await service.checkStatus();

      setState(() {
        _testLoading = false;
        if (service.error != null) {
          _testResult = 'Error: ${service.error}';
        } else if (service.status != null) {
          final s = service.status!;
          if (s.error != null) {
            _testResult = 'Error: ${s.error}';
          } else {
            _testResult =
                'Connected. Authenticated: ${s.authenticated}, Configured: ${s.configured}';
          }
        } else {
          _testResult = 'Connection test completed';
        }
      });
    } catch (e) {
      setState(() {
        _testLoading = false;
        _testResult = 'Test failed: $e';
      });
    }
  }

  void _showError(String message) {
    setState(() => _testResult = 'Error: $message');
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;

    return Dialog(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 500),
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Icon(
                    Icons.key_outlined,
                    color: palette.blue,
                    size: 22,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      'Google Workspace OAuth',
                      style: TextStyle(
                        color: palette.text,
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: const Text('Close'),
                  ),
                ],
              ),
              const SizedBox(height: 20),
              TextField(
                controller: _clientIdController,
                decoration: InputDecoration(
                  labelText: 'OAuth Client ID',
                  labelStyle: TextStyle(color: palette.muted),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                  prefixIcon: Icon(Icons.key_outlined, color: palette.muted),
                ),
              ),
              const SizedBox(height: 16),
              TextField(
                controller: _clientSecretController,
                obscureText: true,
                decoration: InputDecoration(
                  labelText: 'OAuth Client Secret',
                  labelStyle: TextStyle(color: palette.muted),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                  prefixIcon:
                      Icon(Icons.lock_outline, color: palette.muted),
                ),
              ),
              const SizedBox(height: 16),
              TextField(
                controller: _baseUrlController,
                decoration: InputDecoration(
                  labelText: 'API Base URL (optional)',
                  hintText: 'http://localhost:5678',
                  labelStyle: TextStyle(color: palette.muted),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(8),
                  ),
                  prefixIcon: Icon(Icons.link, color: palette.muted),
                ),
              ),
              if (_testResult != null) ...[
                const SizedBox(height: 16),
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: _testResult!.startsWith('Error') ||
                            _testResult!.startsWith('Test failed')
                        ? palette.red.withValues(alpha: 0.1)
                        : palette.green.withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                      color: _testResult!.startsWith('Error') ||
                              _testResult!.startsWith('Test failed')
                          ? palette.red.withValues(alpha: 0.3)
                          : palette.green.withValues(alpha: 0.3),
                    ),
                  ),
                  child: Row(
                    children: [
                      Icon(
                        _testResult!.startsWith('Error') ||
                                _testResult!.startsWith('Test failed')
                            ? Icons.error_outline
                            : Icons.check_circle_outline,
                        size: 18,
                        color: _testResult!.startsWith('Error') ||
                                _testResult!.startsWith('Test failed')
                            ? palette.red
                            : palette.green,
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          _testResult!,
                          style: TextStyle(
                            color: _testResult!.startsWith('Error') ||
                                    _testResult!.startsWith('Test failed')
                                ? palette.red
                                : palette.green,
                            fontSize: 13,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
              const SizedBox(height: 20),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    onPressed:
                        _saving || _testLoading ? null : () => Navigator.of(context).pop(),
                    child: const Text('Cancel'),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: _testLoading ? null : _testConnection,
                    icon: _testLoading
                        ? SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Icon(Icons.check_circle_outline, size: 18),
                    label: Text(_testLoading ? 'Testing...' : 'Test'),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: _saving ? null : _saveConfig,
                    icon: _saving
                        ? SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Icon(Icons.save, size: 18),
                    label: Text(_saving ? 'Saving...' : 'Save'),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

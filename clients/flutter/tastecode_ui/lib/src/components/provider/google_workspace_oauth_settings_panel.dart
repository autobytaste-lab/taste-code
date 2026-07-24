// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

/// Builder callback for creating a [GoogleWorkspaceOAuthController].
typedef GoogleWorkspaceOAuthControllerBuilder = GoogleWorkspaceOAuthController
    Function(
  TasteCodeApi api,
);

/// Widget that manages Google Workspace OAuth connections.
///
/// This widget provides:
/// - OAuth status display
/// - Connect/disconnect buttons
/// - Token management (clear tokens)
/// - User info display when authenticated
class GoogleWorkspaceOAuthSettingsPanel extends StatefulWidget {
  const GoogleWorkspaceOAuthSettingsPanel({
    super.key,
    required this.clientId,
    required this.clientSecret,
    required this.controllerBuilder,
    this.onStatusChanged,
  });

  final String clientId;
  final String clientSecret;
  final GoogleWorkspaceOAuthControllerBuilder controllerBuilder;
  final Function(GoogleOAuthStatusResponse? status)? onStatusChanged;

  @override
  State<GoogleWorkspaceOAuthSettingsPanel> createState() =>
      _GoogleWorkspaceOAuthSettingsPanelState();
}

class _GoogleWorkspaceOAuthSettingsPanelState
    extends State<GoogleWorkspaceOAuthSettingsPanel> {
  GoogleWorkspaceOAuthController? _controller;
  GoogleOAuthStatusResponse? _cachedStatus;
  String? _statusError;

  @override
  void initState() {
    super.initState();
    _controller = widget.controllerBuilder(
      TasteCodeApi(
        baseUrl: _getCurrentBaseUrl(),
      ),
    );
    _controller!.addListener(_onControllerChanged);
    _loadStatus();
  }

  @override
  void didUpdateWidget(covariant GoogleWorkspaceOAuthSettingsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.clientId != widget.clientId ||
        oldWidget.clientSecret != widget.clientSecret) {
      _controller?.removeListener(_onControllerChanged);
      _controller = widget.controllerBuilder(
        TasteCodeApi(
          baseUrl: _getCurrentBaseUrl(),
        ),
      );
      _controller!.addListener(_onControllerChanged);
      _loadStatus();
    }
  }

  @override
  void dispose() {
    _controller?.removeListener(_onControllerChanged);
    _controller?.dispose();
    super.dispose();
  }

  String _getCurrentBaseUrl() {
    // Use the default TasteCode API base URL
    return '';
  }

  void _onControllerChanged() {
    if (!mounted) return;
    setState(() {
      _cachedStatus = _controller?.status;
      _statusError = _controller?.error;
    });
    widget.onStatusChanged?.call(_cachedStatus);
  }

  Future<void> _loadStatus() async {
    if (_controller != null && !_controller!.loading) {
      await _controller!.checkStatus();
      _cachedStatus = _controller?.status;
      _statusError = _controller?.error;
    }
  }

  Future<void> _handleConnect() async {
    if (_controller == null || _controller!.loading) return;
    final authUrl = await _controller!.initiateOAuth();
    final palette = context.tcPalette;
    if (authUrl != null) {
      await Clipboard.setData(ClipboardData(text: authUrl));
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: const Text('Authorization URL copied to clipboard.'),
            backgroundColor: palette.blue,
          ),
        );
      }
    }
  }

  Future<void> _handleDisconnect() async {
    if (_controller == null || _controller!.loading) return;
    final cleared = await _controller!.clearTokens();
    final palette = context.tcPalette;
    if (cleared && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: const Text('Google Workspace tokens cleared.'),
          backgroundColor: palette.green,
        ),
      );
    } else if (mounted && _controller?.error != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('Failed to clear tokens: ${_controller!.error}'),
          backgroundColor: palette.red,
        ),
      );
    }
  }

  Widget _buildStatusWidget() {
    final status = _cachedStatus;
    if (status == null) {
      return _buildLoadingOrError();
    }

    if (!status.configured) {
      return _buildNotConfiguredWidget();
    }

    if (status.error != null) {
      return _buildErrorWidget(status.error!);
    }

    if (status.authenticated) {
      return _buildAuthenticatedWidget(status);
    }

    if (status.expired) {
      return _buildExpiredWidget();
    }

    return _buildNotAuthenticatedWidget();
  }

  Widget _buildLoadingOrError() {
    final controller = _controller;
    if (controller?.loading == true) {
      return _buildLoadingWidget();
    }
    if (_statusError != null) {
      return _buildErrorWidget(_statusError!);
    }
    return _buildNotConfiguredWidget();
  }

  Widget _buildLoadingWidget() {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Row(
        children: [
          SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              color: context.tcPalette.blue,
            ),
          ),
          const SizedBox(width: 12),
          Text(
            'Loading status...',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 12,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildErrorWidget(String error) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.red.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.red.withValues(alpha: 0.3),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.error_outline,
                size: 14,
                color: context.tcPalette.red,
              ),
              const SizedBox(width: 8),
              Text(
                'Error',
                style: TextStyle(
                  color: context.tcPalette.red,
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            error,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildNotConfiguredWidget() {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Google Workspace OAuth not configured',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            'OAuth configuration must be set up on the server side before connecting.',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAuthenticatedWidget(GoogleOAuthStatusResponse status) {
    final userInfo = status.userInfo;
    final scopes = status.scopes;

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.green.withValues(alpha: 0.05),
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.green.withValues(alpha: 0.3),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.check_circle,
                size: 14,
                color: context.tcPalette.green,
              ),
              const SizedBox(width: 8),
              Text(
                'Connected',
                style: TextStyle(
                  color: context.tcPalette.green,
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          if (userInfo != null) ...[
            _OAuthInfoRow(
              icon: Icons.person_outline,
              label: 'User',
              value: userInfo.name.isNotEmpty ? userInfo.name : userInfo.email,
            ),
            const SizedBox(height: 4),
            _OAuthInfoRow(
              icon: Icons.email_outlined,
              label: 'Email',
              value: userInfo.email,
            ),
            const SizedBox(height: 4),
            _OAuthInfoRow(
              icon: Icons.verified_user_outlined,
              label: 'Verified',
              value: userInfo.verifiedEmail ? 'Yes' : 'No',
            ),
            const SizedBox(height: 4),
          ],
          if (scopes != null && scopes.isNotEmpty) ...[
            _OAuthInfoRow(
              icon: Icons.key_outlined,
              label: 'Scopes',
              value: '${scopes.length} scope${scopes.length > 1 ? 's' : ''}',
            ),
            const SizedBox(height: 4),
          ],
          if (status.hasRefreshToken)
            _OAuthInfoRow(
              icon: Icons.refresh_outlined,
              label: 'Refresh',
              value: 'Available',
            ),
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: _handleDisconnect,
              style: ElevatedButton.styleFrom(
                backgroundColor: context.tcPalette.red,
                foregroundColor: Colors.white,
                elevation: 0,
                padding: const EdgeInsets.symmetric(vertical: 8),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(6),
                ),
              ),
              child: const Text(
                'Disconnect',
                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildExpiredWidget() {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.yellow.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.yellow.withValues(alpha: 0.3),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.warning_amber_outlined,
                size: 14,
                color: context.tcPalette.yellow,
              ),
              const SizedBox(width: 8),
              Text(
                'Token Expired',
                style: TextStyle(
                  color: context.tcPalette.yellow,
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            'Your Google Workspace OAuth token has expired. Please reconnect to refresh.',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
            ),
          ),
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: _handleConnect,
              style: ElevatedButton.styleFrom(
                backgroundColor: context.tcPalette.blue,
                foregroundColor: Colors.white,
                elevation: 0,
                padding: const EdgeInsets.symmetric(vertical: 8),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(6),
                ),
              ),
              child: const Text(
                'Reconnect',
                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildNotAuthenticatedWidget() {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedSurface,
        borderRadius: BorderRadius.circular(9),
        border: Border.all(
          color: context.tcPalette.lineSubtle.withValues(alpha: 0.74),
          width: 0.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Not Connected',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            'Authorize Google Workspace access to enable integration features.',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
            ),
          ),
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: _handleConnect,
              style: ElevatedButton.styleFrom(
                backgroundColor: context.tcPalette.blue,
                foregroundColor: Colors.white,
                elevation: 0,
                padding: const EdgeInsets.symmetric(vertical: 8),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(6),
                ),
              ),
              child: const Text(
                'Connect',
                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
              ),
            ),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Google Workspace',
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 13,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 8),
        _buildStatusWidget(),
        const SizedBox(height: 12),
        Text(
          'OAuth Scopes',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 11,
            fontWeight: FontWeight.w500,
          ),
        ),
        const SizedBox(height: 6),
        Wrap(
          spacing: 6,
          runSpacing: 6,
          children: GoogleOAuthScopes.minimal.map((scope) {
            final displayName = _getScopeDisplayName(scope);
            return Container(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              decoration: BoxDecoration(
                color: context.tcPalette.elevatedSurface,
                borderRadius: BorderRadius.circular(4),
                border: Border.all(
                  color: context.tcPalette.lineSubtle,
                  width: 0.5,
                ),
              ),
              child: Text(
                displayName,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 10,
                ),
              ),
            );
          }).toList(),
        ),
      ],
    );
  }

  String _getScopeDisplayName(String scope) {
    switch (scope) {
      case GoogleOAuthScopes.profile:
        return 'Profile';
      case GoogleOAuthScopes.email:
        return 'Email';
      case GoogleOAuthScopes.driveReadonly:
        return 'Drive (Read)';
      case GoogleOAuthScopes.gmailReadonly:
        return 'Gmail (Read)';
      case GoogleOAuthScopes.calendarReadonly:
        return 'Calendar (Read)';
      case GoogleOAuthScopes.driveFull:
        return 'Drive (Full)';
      case GoogleOAuthScopes.gmailFull:
        return 'Gmail (Full)';
      case GoogleOAuthScopes.calendarFull:
        return 'Calendar (Full)';
      default:
        return scope;
    }
  }
}

class _OAuthInfoRow extends StatelessWidget {
  const _OAuthInfoRow({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(
          icon,
          size: 12,
          color: context.tcPalette.muted,
        ),
        const SizedBox(width: 6),
        Text(
          '$label: ',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 11,
          ),
        ),
        Flexible(
          child: Text(
            value,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 11,
              fontWeight: FontWeight.w500,
            ),
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}

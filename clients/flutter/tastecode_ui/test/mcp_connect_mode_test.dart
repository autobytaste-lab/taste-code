import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/domain/workflow_modes.dart';

void main() {
  test('MCP Connect mode label, icon, and toggle order are defined', () {
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.mcpConnect), 'MCP Connect');
    expect(
      tasteCodeUIModeTooltip(TasteCodeUIMode.mcpConnect),
      contains('MCP Connect'),
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.pluginMcp),
      TasteCodeUIMode.mcpConnect,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.mcpConnect),
      TasteCodeUIMode.design,
    );
  });

  test('MCP Connect mode turns URL input into slash command', () {
    expect(
      mcpConnectModePromptForInput('https://github.com/example/repo'),
      '/mcp connect "https://github.com/example/repo"',
    );
    expect(
      mcpConnectModeDisplayText('https://github.com/example/repo'),
      'mcp connect: "https://github.com/example/repo"',
    );
  });

  test('MCP Connect test prompt targets client id', () {
    expect(
      mcpConnectTestPrompt('mcp-client-github-example-repo'),
      '/mcp connect-test mcp-client-github-example-repo',
    );
  });

  test('MCP Connect mode preserves explicit mcp slash command', () {
    expect(
      mcpConnectModePromptForInput('/mcp list'),
      '/mcp list',
    );
    expect(
      mcpConnectModeDisplayText('/mcp list'),
      '/mcp list',
    );
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

Widget _wrapTerminalPanel({
  required List<EmbeddedTerminalSession> terminals,
  String? activeTerminalId,
  required ValueChanged<String> onSelectTerminal,
  bool readOnly = false,
}) {
  return MaterialApp(
    home: Scaffold(
      body: SizedBox(
        width: 900,
        height: 420,
        child: buildTerminalPanelForTesting(
          terminals: terminals,
          activeTerminalId: activeTerminalId,
          onSelectTerminal: onSelectTerminal,
          readOnly: readOnly,
        ),
      ),
    ),
  );
}

EmbeddedTerminalSession _terminal({
  required String id,
  required String name,
  String cwd = '/Users/dev/workspace/taste-code',
  String title = '',
}) {
  final session = EmbeddedTerminalSession(id: id, name: name, cwd: cwd);
  session.title = title;
  return session;
}

void main() {
  testWidgets('terminal top bar remains the only visible terminal header',
      (tester) async {
    final terminal = _terminal(
      id: 'terminal-1',
      name: 'Terminal 1',
      title: 'shell title from runtime',
    );
    addTearDown(terminal.dispose);

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [terminal],
        activeTerminalId: terminal.id,
        onSelectTerminal: (_) {},
      ),
    );
    await tester.pump();

    expect(find.text('Terminal'), findsOneWidget);
    expect(find.text('Terminal 1'), findsOneWidget);
    expect(find.text('shell title from runtime'), findsNothing);
    expect(find.byIcon(Icons.call_split), findsOneWidget);
    expect(find.byIcon(Icons.delete_sweep_outlined), findsOneWidget);
  });

  testWidgets('split terminals keep dividers and pane selection callbacks',
      (tester) async {
    final first = _terminal(id: 'terminal-1', name: 'Terminal 1');
    final second = _terminal(id: 'terminal-2', name: 'Terminal 2');
    addTearDown(first.dispose);
    addTearDown(second.dispose);
    final selected = <String>[];

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [first, second],
        activeTerminalId: first.id,
        onSelectTerminal: selected.add,
      ),
    );
    await tester.pump();

    expect(find.byType(VerticalDivider), findsOneWidget);
    expect(find.byType(Divider), findsOneWidget);
    expect(find.text('Terminal 1'), findsOneWidget);
    expect(find.text('Terminal 2'), findsOneWidget);

    await tester.tap(find.text('Terminal 2'));
    await tester.pump();

    expect(selected, contains('terminal-2'));
  });

  testWidgets('read-only terminal keeps top label without action buttons',
      (tester) async {
    final terminal = _terminal(id: 'terminal-1', name: 'Terminal 1');
    addTearDown(terminal.dispose);

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [terminal],
        activeTerminalId: terminal.id,
        onSelectTerminal: (_) {},
        readOnly: true,
      ),
    );
    await tester.pump();

    expect(find.text('Terminal'), findsOneWidget);
    expect(find.text('Read-only output'), findsOneWidget);
    expect(find.byIcon(Icons.call_split), findsNothing);
    expect(find.byIcon(Icons.delete_sweep_outlined), findsNothing);
  });
}

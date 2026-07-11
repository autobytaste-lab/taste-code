import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  test('DiagnosticsProbe records duplicate tool-call suspicion', () {
    final probe = DiagnosticsProbe(maxToolTraces: 3);
    final tool = RuntimeTool(
      id: 'call_1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    );

    probe.toggleMonitoring();

    probe.recordToolTrace(
      seq: 7,
      phase: 'assistant:active',
      chatId: 'chat-1',
      active: true,
      tool: tool,
      displayToolCount: 2,
      matchingDisplayToolCount: 2,
      feedToolCount: 1,
      matchingFeedToolCount: 1,
    );

    expect(probe.toolTraces, hasLength(1));
    expect(probe.toolTraces.single.duplicateSuspected, isTrue);
    expect(probe.duplicateToolTraceCount, 1);
    expect(probe.toolTraces.single.summary, contains('display 2/2'));
  });

  test('DiagnosticsProbe caps tool trace ring buffer', () {
    final probe = DiagnosticsProbe(maxToolTraces: 2);
    probe.toggleMonitoring();
    for (var i = 0; i < 3; i += 1) {
      probe.recordToolTrace(
        seq: i,
        phase: 'feed:update',
        chatId: 'chat-1',
        active: true,
        tool: RuntimeTool(
          id: 'call_$i',
          name: 'bash',
          input: '{}',
          output: '',
          isError: false,
          running: false,
        ),
        displayToolCount: 1,
        matchingDisplayToolCount: 1,
        feedToolCount: 1,
        matchingFeedToolCount: 1,
      );
    }

    expect(probe.toolTraces.map((entry) => entry.seq), [1, 2]);
  });

  test('DiagnosticsProbe does not flag normal tool pipeline phases', () {
    final probe = DiagnosticsProbe();
    final tool = RuntimeTool(
      id: 'call_1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    );

    probe.toggleMonitoring();

    for (final phase in ['event:active', 'assistant:active', 'feed:update']) {
      probe.recordToolTrace(
        seq: 12,
        phase: phase,
        chatId: 'chat-1',
        active: true,
        tool: tool,
        displayToolCount: 1,
        matchingDisplayToolCount: 1,
        feedToolCount: 1,
        matchingFeedToolCount: 1,
      );
    }

    expect(probe.duplicateToolTraceCount, 0);
    expect(
      probe.toolTraces.map((entry) => entry.samePhaseFingerprintCount),
      [1, 1, 1],
    );
  });

  test('DiagnosticsProbe flags repeated same-phase tool input', () {
    final probe = DiagnosticsProbe();
    final tool = RuntimeTool(
      id: 'call_1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    );

    probe.toggleMonitoring();

    for (var i = 0; i < 2; i += 1) {
      probe.recordToolTrace(
        seq: 20 + i,
        phase: 'event:active',
        chatId: 'chat-1',
        active: true,
        tool: tool,
        displayToolCount: 1,
        matchingDisplayToolCount: 1,
        feedToolCount: 1,
        matchingFeedToolCount: 1,
      );
    }

    expect(probe.toolTraces.last.duplicateSuspected, isTrue);
    expect(probe.toolTraces.last.samePhaseFingerprintCount, 2);
    expect(probe.toolTraces.last.samePhaseIdCount, 2);
    expect(probe.toolTraces.last.summary, contains('same phase+input x2'));
  });

  test('diagnostics tool matching separates same-name different inputs', () {
    final target = RuntimeTool(
      id: 'call_1',
      name: 'bash',
      input: '{"command":"git status --short"}',
      output: '',
      isError: false,
      running: true,
    );
    final sameNameDifferentInput = RuntimeTool(
      id: 'call_2',
      name: 'bash',
      input: '{"command":"git diff --stat"}',
      output: '',
      isError: false,
      running: true,
    );

    expect(
      diagnosticsToolTraceMatches(target, sameNameDifferentInput),
      isFalse,
    );
  });

  test('diagnostics tool matching accepts same fingerprint across ids', () {
    final target = RuntimeTool(
      id: 'call_1',
      name: 'bash',
      input: '{"command":"git status --short"}',
      output: '',
      isError: false,
      running: true,
    );
    final sameInputDifferentId = RuntimeTool(
      id: 'call_2',
      name: 'bash',
      input: '{ "command" : "git status --short" }',
      output: '',
      isError: false,
      running: true,
    );

    expect(diagnosticsToolTraceMatches(target, sameInputDifferentId), isTrue);
  });
}

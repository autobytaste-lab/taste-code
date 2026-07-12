// Unit tests for vLLM/qwen3xml tool call XML block stripping in the display.
//
// Validates that raw XML blocks such as <tool_call>...</tool_call>,
// <function=bash>...</function>, and legacy <tool_code>...</tool_code> are
// correctly stripped from assistant text before rendering, both:
//   1. via streamed ChatMessage text elements
//   2. via the display fallback (_normaliseAssistantTextForDisplay in ChatMessage)

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

const _vllmResponsesEofPayload = 'function=bash><parameter=command>\n'
    'cd /Users/dev/autobytaste/taste-code && git push origin platform/window'
    '</parameter></function></tool_call>\n'
    'Error: send stream message: stream error: API error: Post '
    '"http://192.168.100.242:8000/v1/responses": EOF';

const _vllmResponsesEofVisibleError =
    'Error: send stream message: stream error: API error: Post '
    '"http://192.168.100.242:8000/v1/responses": EOF';

/// Regex patterns duplicated from the source code for white-box unit testing
/// of the stripping logic. These match the patterns in:
///   - _normaliseAssistantTextForDisplay in
///     runtime_assistant_text_normalization.dart
final _toolCallBlockPattern = RegExp(
  r'<\s*tool_calls?\b[^>]*>.*?(?:<\s*/\s*tool_calls?\s*>|$)',
  dotAll: true,
  caseSensitive: false,
);
final _functionBlockPattern = RegExp(
  r'''(?:<\s*function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)function\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
  dotAll: true,
  caseSensitive: false,
);
final _parameterBlockPattern = RegExp(
  r'''(?:<\s*parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>|$)|(?:^|\s)parameter\s*=\s*["']?[^>"']+["']?\s*>.*?(?:(?:<\s*/\s*parameter(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>)?(?:<\s*/\s*tool_calls?\s*>)?)|(?:<\s*/\s*function(?:\s*=\s*[^>]*)?\s*>(?:<\s*/\s*tool_calls?\s*>)?)|<\s*/\s*tool_calls?\s*>|$)\s*)''',
  dotAll: true,
  caseSensitive: false,
);
final _danglingCloseTagPattern = RegExp(
  r'<\s*/\s*(?:parameter|function)(?:\s*=\s*[^>]*)?\s*>|<\s*/\s*tool_calls?\s*>',
  dotAll: true,
  caseSensitive: false,
);
final _orphanNamedCloseTailPattern = RegExp(
  r'(^|\s)(?:=\s*[A-Za-z_][\w.-]*|[A-Za-z_][\w.-]*\s*=\s*[A-Za-z_][\w.-]*[_-][\w.-]*|[A-Za-z_][\w.-]*[_-][\w.-]*)\s*>',
  caseSensitive: false,
);
final _toolCodeBlockPattern = RegExp(
  r'<\s*tool_code\b[^>]*>.*?<\s*/\s*tool_code\s*>',
  dotAll: true,
  caseSensitive: false,
);

/// Applies the same stripping logic that _normaliseAssistantTextForDisplay
/// uses, exposed here for unit testing.
String _stripToolCallBlocks(String text) {
  var result = text;
  result = result.replaceAll(_toolCallBlockPattern, '');
  result = result.replaceAll(_functionBlockPattern, '');
  result = result.replaceAll(_parameterBlockPattern, '');
  result = result.replaceAll(_toolCodeBlockPattern, '');
  result = result.replaceAll(_danglingCloseTagPattern, '');
  result = result.replaceAllMapped(
    _orphanNamedCloseTailPattern,
    (match) => match.group(1) ?? '',
  );
  // Also trim trailing whitespace/newlines like the source does.
  while (result.endsWith('\n') || result.endsWith(' ')) {
    result = result.substring(0, result.length - 1);
  }
  return result;
}

/// Helper to create a ChatMessage with text set directly (bypassing
/// appendText so that elements remains empty and the
/// _normaliseAssistantTextForDisplay path is exercised).
ChatMessage _messageWithText(String text) {
  final msg = ChatMessage.assistant('');
  msg.text = text;
  return msg;
}

void main() {
  group('XML tool call block stripping logic', () {
    // -----------------------------------------------------------------------
    // White-box unit tests of the regex patterns
    // -----------------------------------------------------------------------
    test('strips <function=bash>...</function> block', () {
      const input = 'Hello <function=bash>ls -la</function> world';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Hello  world');
    });

    test('strips complete <tool_call> XML wrapper with qwen content', () {
      const input = '''
Before
<tool_call>
<function=read_file>
<parameter=path>README.md</parameter>
</function>
</tool_call>
After''';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before\n\nAfter');
    });

    test('strips complete <tool_call> XML wrapper with JSON content', () {
      const input =
          'Before <tool_call>{"name":"read_file","arguments":{"path":"README.md"}}</tool_call> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before  after');
    });

    test('strips plural and uppercase tool call XML wrappers', () {
      const input =
          'Before <TOOL_CALLS>{"name":"read_file","arguments":{"path":"README.md"}}</TOOL_CALLS> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before  after');
    });

    test('strips unterminated streaming <tool_call> block', () {
      const input =
          'Before <tool_call>{"name":"read_file","arguments":{"path":"README.md"}';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before');
    });

    test('strips orphaned vLLM function fragment after stream EOF', () {
      const input = _vllmResponsesEofPayload;
      final result = _stripToolCallBlocks(input);
      expect(result, _vllmResponsesEofVisibleError);
    });

    test('strips orphaned vLLM parameter fragment after stream EOF', () {
      const input =
          'parameter=command>git status</parameter></function></tool_call>\nError: EOF';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Error: EOF');
    });

    test('strips <function=read_file>...</function> block', () {
      const input =
          'Check this file: <function=read_file><file>main.dart</file></function>';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Check this file:');
    });

    test('strips multiple <function=...> blocks', () {
      const input =
          'Step 1: <function=bash>ls</function>\nStep 2: <function=read_file>main.dart</function>\nDone.';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Step 1: \nStep 2: \nDone.');
    });

    test('strips legacy <tool_code>...</tool_code> blocks', () {
      const input = 'Before <tool_code>{"name":"bash"}</tool_code> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before  after');
    });

    test('strips mixed <function> and <tool_code> blocks', () {
      const input =
          'A <function=bash>cmd</function> B <tool_code>code</tool_code> C';
      final result = _stripToolCallBlocks(input);
      expect(result, 'A  B  C');
    });

    test('preserves text with no XML blocks', () {
      const input = 'Hello world, this is clean text.';
      final result = _stripToolCallBlocks(input);
      expect(result, input);
    });

    test('handles empty input', () {
      const input = '';
      final result = _stripToolCallBlocks(input);
      expect(result, '');
    });

    test('handles input that is entirely XML blocks', () {
      const input = '<function=bash>ls</function><tool_code>code</tool_code>';
      final result = _stripToolCallBlocks(input);
      expect(result, '');
    });

    test('strips trailing whitespace', () {
      const input = 'Hello world   \n\n';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Hello world');
    });

    test('strips <function> block with attributes in name', () {
      const input = '<function=bash_highlight>cmd</function>';
      final result = _stripToolCallBlocks(input);
      expect(result, '');
    });

    test('strips <function> block with complex content including newlines', () {
      const input =
          'Result:\n<function=bash>\nls -la\necho "hello"\n</function>\nDone.';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Result:\n\nDone.');
    });

    test('strips named vLLM XML closing tags', () {
      const input =
          'Before <function=bash><parameter=command>ls</parameter=command></function=bash> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before  after');
    });

    test('strips orphaned named close tag tails', () {
      const input = 'Done =bash> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Done  after');
    });

    test('strips orphaned tool-name close tag tails', () {
      const input = 'Done grep_search> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Done  after');
    });

    test('strips orphaned prefixed tool-name close tag tails', () {
      const input = 'Done t=todo_write> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Done  after');
    });

    test('strips supported dangling XML close tag variants', () {
      const cases = <String, String>{
        'Before </tool_call> after': 'Before  after',
        'Before </tool_calls> after': 'Before  after',
        'Before </function> after': 'Before  after',
        'Before </function=bash> after': 'Before  after',
        'Before </FUNCTION = bash> after': 'Before  after',
        'Before </parameter> after': 'Before  after',
        'Before </parameter=command> after': 'Before  after',
        'Before </PARAMETER = command> after': 'Before  after',
        'Before =bash> after': 'Before  after',
        'Before grep_search> after': 'Before  after',
        'Before read_file> after': 'Before  after',
        'Before tool-name> after': 'Before  after',
        'Before t=todo_write> after': 'Before  after',
      };

      for (final entry in cases.entries) {
        expect(
          _stripToolCallBlocks(entry.key),
          entry.value,
          reason: entry.key,
        );
      }
    });

    test('strips complete XML blocks with supported close tag variants', () {
      const cases = <String, String>{
        'Before <tool_call>{"name":"bash"}</tool_call> after': 'Before  after',
        'Before <tool_calls>{"name":"bash"}</tool_calls> after':
            'Before  after',
        'Before <function=bash><parameter=command>pwd</parameter></function> after':
            'Before  after',
        'Before <function=bash><parameter=command>pwd</parameter=command></function=bash> after':
            'Before  after',
        'Before <FUNCTION = "bash"><PARAMETER = "command">pwd</PARAMETER = command></FUNCTION = bash> after':
            'Before  after',
      };

      for (final entry in cases.entries) {
        expect(
          _stripToolCallBlocks(entry.key),
          entry.value,
          reason: entry.key,
        );
      }
    });

    test('preserves ordinary greater-than text while stripping close tails',
        () {
      const input = 'Use value>threshold and a > b.';
      final result = _stripToolCallBlocks(input);
      expect(result, input);
    });

    test('strips quoted and spaced qwen3xml tags', () {
      const input =
          'Before <FUNCTION = "bash"><PARAMETER = \'command\'>ls</PARAMETER = command></FUNCTION = bash> after';
      final result = _stripToolCallBlocks(input);
      expect(result, 'Before  after');
    });

    // -----------------------------------------------------------------------
    // Tests through the ChatMessage.displayElements path
    // -----------------------------------------------------------------------
    test('ChatMessage displayElements strips <function> blocks', () {
      final msg = _messageWithText('Hello <function=bash>ls</function> world');
      final elements = msg.displayElements;

      expect(elements.length, greaterThanOrEqualTo(1));
      // The first element should be text
      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, contains('Hello'));
      expect(textElement.text, contains('world'));
      expect(textElement.text, isNot(contains('<function=bash>')));
      expect(textElement.text, isNot(contains('</function>')));
    });

    test('ChatMessage displayElements strips <tool_call> wrappers', () {
      final msg = _messageWithText(
          'Hello <tool_call>{"name":"bash","arguments":{"cmd":"ls"}}</tool_call> world');
      final elements = msg.displayElements;

      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, contains('Hello'));
      expect(textElement.text, contains('world'));
      expect(textElement.text, isNot(contains('<tool_call>')));
      expect(textElement.text, isNot(contains('</tool_call>')));
      expect(textElement.text, isNot(contains('"name":"bash"')));
    });

    test('ChatMessage displayElements strips orphaned vLLM XML fragments', () {
      final msg = _messageWithText(
          'function=bash><parameter=command>git push origin platform/window</parameter></function></tool_call>\nError: EOF');
      final elements = msg.displayElements;

      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, 'Error: EOF');
      expect(textElement.text, isNot(contains('function=bash')));
      expect(textElement.text, isNot(contains('parameter=command')));
      expect(textElement.text, isNot(contains('</tool_call>')));
    });

    test('ChatMessage displayElements strips streamed split function blocks',
        () {
      final msg = ChatMessage.assistant('', turnDone: false);
      msg.appendText('Before ');
      msg.appendText('<func');
      msg.appendText('tion=bash><parameter=command>git status');
      msg.appendText('</parameter=command></function=bash>');
      msg.appendText(' after');

      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(text, 'Before  after');
      expect(text, isNot(contains('<func')));
      expect(text, isNot(contains('function=bash')));
      expect(text, isNot(contains('git status')));
      expect(text, isNot(contains('</function')));
    });

    test('ChatMessage displayElements strips text split across elements', () {
      final msg = ChatMessage.assistant('', turnDone: false);
      msg.elements.add(ConversationElement.text('Before <tool'));
      msg.elements.add(ConversationElement.text('_call>'));
      msg.elements.add(ConversationElement.text(
          '<function=bash><parameter=command>git status</parameter></function></tool_call> after'));

      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(text, 'Before  after');
      expect(text, isNot(contains('<tool')));
      expect(text, isNot(contains('function=bash')));
      expect(text, isNot(contains('git status')));
    });

    test('ChatMessage displayElements strips split named close tag tail', () {
      final msg = ChatMessage.assistant('', turnDone: false);
      msg.elements.add(ConversationElement.text('Before '));
      msg.elements.add(ConversationElement.text('</function'));
      msg.elements.add(ConversationElement.text('=bash> after'));

      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(text, 'Before  after');
      expect(text, isNot(contains('=bash>')));
      expect(text, isNot(contains('</function')));
    });

    test('ChatMessage displayElements strips split tool-name close tag tail',
        () {
      final msg = ChatMessage.assistant('', turnDone: false);
      msg.elements.add(ConversationElement.text('Before '));
      msg.elements.add(ConversationElement.text('</function='));
      msg.elements.add(ConversationElement.text('grep_search> after'));

      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(text, 'Before  after');
      expect(text, isNot(contains('grep_search>')));
      expect(text, isNot(contains('</function')));
    });

    test('ChatMessage displayElements strips close tag variants', () {
      const cases = <String, String>{
        'Before </tool_call> after': 'Before  after',
        'Before </tool_calls> after': 'Before  after',
        'Before </function> after': 'Before  after',
        'Before </function=bash> after': 'Before  after',
        'Before </parameter> after': 'Before  after',
        'Before </parameter=command> after': 'Before  after',
        'Before =bash> after': 'Before  after',
        'Before grep_search> after': 'Before  after',
        'Before t=todo_write> after': 'Before  after',
      };

      for (final entry in cases.entries) {
        final msg = _messageWithText(entry.key);
        final text = msg.displayElements
            .where((e) => e.kind == ConversationElementKind.text)
            .map((e) => e.text)
            .join();

        expect(text, entry.value, reason: entry.key);
      }
    });

    test('ChatMessage displayElements strips legacy <tool_code> blocks', () {
      final msg = _messageWithText('A <tool_code>bash</tool_code> B');
      final elements = msg.displayElements;

      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, contains('A'));
      expect(textElement.text, contains('B'));
      expect(textElement.text, isNot(contains('<tool_code>')));
      expect(textElement.text, isNot(contains('</tool_code>')));
    });

    test('ChatMessage displayElements strips trailing whitespace', () {
      final msg = _messageWithText('Final answer.  \n\n\n');
      final elements = msg.displayElements;

      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, 'Final answer.');
      expect(textElement.text, isNot(endsWith(' ')));
      expect(textElement.text, isNot(endsWith('\n')));
    });

    test('ChatMessage displayElements preserves clean text', () {
      const clean = 'The duplicate display issue is now fixed.';
      final msg = _messageWithText(clean);
      final elements = msg.displayElements;

      final textElement = elements.firstWhere(
        (e) => e.kind == ConversationElementKind.text,
      );
      expect(textElement.text, clean);
    });

    test('ChatMessage displayElements handles only-XML content', () {
      final msg = _messageWithText(
          '<function=bash>ls</function><tool_code>x</tool_code>');
      final elements = msg.displayElements;

      // After stripping, the text element exists but its content is empty.
      final textElements =
          elements.where((e) => e.kind == ConversationElementKind.text);
      expect(textElements, isNotEmpty);
      expect(textElements.first.text, '');
    });
  });

  // -----------------------------------------------------------------------
  // Widget-level tests using ConversationMessageTestHarness
  // -----------------------------------------------------------------------
  group('ConversationMessageTestHarness XML strip rendering', () {
    testWidgets('renders assistant text without visible <function> blocks',
        (tester) async {
      final msg = ChatMessage.assistant(
        'Hello <function=bash>ls</function> world',
      );
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      // The raw XML tags must NOT appear in the rendered output.
      expect(find.textContaining('<function='), findsNothing);
      expect(find.textContaining('</function>'), findsNothing);
      // The clean text should still be visible.
      expect(find.textContaining('Hello'), findsOneWidget);
      expect(find.textContaining('world'), findsOneWidget);
    });

    testWidgets('renders assistant text without visible <tool_call> blocks',
        (tester) async {
      final msg = ChatMessage.assistant(
        'Hello <tool_call>{"name":"bash","arguments":{"cmd":"ls"}}</tool_call> world',
      );
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      expect(find.textContaining('<tool_call>'), findsNothing);
      expect(find.textContaining('</tool_call>'), findsNothing);
      expect(find.textContaining('"name":"bash"'), findsNothing);
      expect(find.textContaining('Hello'), findsOneWidget);
      expect(find.textContaining('world'), findsOneWidget);
    });

    testWidgets('renders stream EOF error without orphaned vLLM XML',
        (tester) async {
      final msg = ChatMessage.assistant(_vllmResponsesEofPayload);
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      expect(find.textContaining('function=bash'), findsNothing);
      expect(find.textContaining('parameter=command'), findsNothing);
      expect(find.textContaining('</tool_call>'), findsNothing);
      expect(
          find.textContaining(_vllmResponsesEofVisibleError), findsOneWidget);
    });

    testWidgets('renders assistant text without visible <tool_code> blocks',
        (tester) async {
      final msg = ChatMessage.assistant('A <tool_code>bash</tool_code> B');
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      expect(find.textContaining('<tool_code>'), findsNothing);
      expect(find.textContaining('</tool_code>'), findsNothing);
      expect(find.textContaining('A'), findsOneWidget);
      expect(find.textContaining('B'), findsOneWidget);
    });

    testWidgets('renders only-XML as empty message', (tester) async {
      final msg = ChatMessage.assistant(
        '<function=bash>ls</function>',
      );
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      // After stripping, the message effectively has no visible text.
      // The widget should not crash or show XML tags.
      expect(find.textContaining('<function='), findsNothing);
      expect(find.textContaining('</function>'), findsNothing);
      expect(find.textContaining('ls'), findsNothing);
    });

    testWidgets('renders mixed XML and normal text correctly', (tester) async {
      final msg = ChatMessage.assistant(
        'Check the file.\n'
        '<function=read_file><file>main.dart</file></function>\n'
        'The result is ready.',
      );
      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      // No raw XML visible
      expect(find.textContaining('<function='), findsNothing);
      expect(find.textContaining('</function>'), findsNothing);
      // Clean text visible
      expect(find.textContaining('Check the file.'), findsOneWidget);
      expect(find.textContaining('The result is ready.'), findsOneWidget);
    });

    testWidgets('renders streamed split vLLM function call without raw XML',
        (tester) async {
      final msg = ChatMessage.assistant('', turnDone: true);
      msg.appendText('Before ');
      msg.appendText('<func');
      msg.appendText('tion=bash><parameter=command>git status');
      msg.appendText('</parameter=command></function=bash>');
      msg.appendText(' after');

      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pumpAndSettle();

      expect(find.textContaining('Before'), findsOneWidget);
      expect(find.textContaining('after'), findsOneWidget);
      expect(find.textContaining('<func'), findsNothing);
      expect(find.textContaining('function=bash'), findsNothing);
      expect(find.textContaining('git status'), findsNothing);
      expect(find.textContaining('</function'), findsNothing);
    });
  });

  group('vLLM conversation display mode', () {
    test('splits complete think XML into reasoning and visible text', () {
      final msg = ChatMessage.assistant(
        'Before <think>planning\nnext step</think>Final answer.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final elements = msg.displayElements;
      expect(elements.map((e) => e.kind), [
        ConversationElementKind.text,
        ConversationElementKind.reasoning,
        ConversationElementKind.text,
      ]);
      expect(elements[0].text, 'Before ');
      expect(elements[1].text, 'planning\nnext step');
      expect(elements[2].text, 'Final answer.');
      expect(elements.map((e) => e.text).join(), isNot(contains('<think>')));
      expect(elements.map((e) => e.text).join(), isNot(contains('</think>')));
    });

    test('handles think tags split across streamed text chunks', () {
      final msg = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      msg.appendText('Intro ');
      msg.appendText('<thi');
      msg.appendText('nk>planning');
      msg.appendText('</thi');
      msg.appendText('nk>Answer');

      final elements = msg.displayElements;
      final reasoning = elements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .map((e) => e.text)
          .join();
      final text = elements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(reasoning, 'planning');
      expect(text, 'Intro Answer');
      expect(reasoning + text, isNot(contains('<thi')));
      expect(reasoning + text, isNot(contains('</thi')));
    });

    test('treats unterminated think XML as reasoning while streaming', () {
      final msg = ChatMessage.assistant(
        'Visible <think>still thinking',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final elements = msg.displayElements;
      expect(
          elements
              .where((e) => e.kind == ConversationElementKind.text)
              .map((e) => e.text)
              .join(),
          'Visible ');
      expect(
          elements
              .where((e) => e.kind == ConversationElementKind.reasoning)
              .map((e) => e.text)
              .join(),
          'still thinking');
    });

    test('strips qwen function XML from vLLM reasoning and text', () {
      final msg = ChatMessage.assistant(
        '<think>Plan <function=bash><parameter=command>pwd</parameter></function></think>'
        'Done <tool_call><function=bash><parameter=command>ls</parameter></function></tool_call>.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final renderedText = msg.displayElements
          .where((e) =>
              e.kind == ConversationElementKind.text ||
              e.kind == ConversationElementKind.reasoning)
          .map((e) => e.text)
          .join('\n');
      final tools = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(renderedText, contains('Plan'));
      expect(renderedText, contains('Done'));
      expect(renderedText, contains('.'));
      expect(tools, hasLength(1));
      expect(tools.single.tool?.name, 'bash');
      expect(tools.single.tool?.input, '{"command":"ls"}');
      expect(renderedText, isNot(contains('<function=')));
      expect(renderedText, isNot(contains('<tool_call>')));
      expect(renderedText, isNot(contains('pwd')));
      expect(renderedText, isNot(contains('ls')));
    });

    test('trims blank display lines around think XML boundaries', () {
      final msg = ChatMessage.assistant(
        '\n<think>\nplanning\n</think>\n\nFinal answer.\n\n',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final reasoning = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .map((e) => e.text)
          .join();
      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(reasoning, 'planning');
      expect(text, 'Final answer.');
      expect(reasoning, isNot(startsWith('\n')));
      expect(text, isNot(startsWith('\n')));
      expect(text, isNot(endsWith('\n')));
    });

    test('does not reinsert vLLM final output already streamed before tools',
        () {
      const streamedText = 'I will inspect the files first.';
      const finalText = 'The duplicate assistant message is fixed.';
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText(streamedText);
      message.upsertTool(RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: 'rg duplicate',
        output: 'match found',
        isError: false,
        running: false,
      ));
      message.appendText(finalText);

      final outputToInsert = finalAssistantOutputToInsert(
        message,
        '$streamedText\n$finalText',
      );

      expect(outputToInsert, isEmpty);
      expect(
        message.displayElements
            .where((e) => e.kind == ConversationElementKind.text)
            .map((e) => e.text)
            .join('\n'),
        allOf(contains(streamedText), contains(finalText)),
      );
    });

    test('trims blank display lines after stripped tool XML blocks', () {
      final msg = ChatMessage.assistant(
        '\n<tool_call><function=bash><parameter=command>pwd</parameter></function></tool_call>\n\nFinal answer.\n',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final text = msg.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join();

      expect(text, 'Final answer.');
      expect(text, isNot(startsWith('\n')));
      expect(text, isNot(endsWith('\n')));
    });

    testWidgets('renders vLLM thinking without raw XML tags', (tester) async {
      final msg = ChatMessage.assistant(
        'Intro <think>planning</think>Answer',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pump();

      expect(find.textContaining('<think>'), findsNothing);
      expect(find.textContaining('</think>'), findsNothing);
      expect(find.textContaining('Intro'), findsOneWidget);
      expect(find.textContaining('Answer'), findsOneWidget);
    });

    testWidgets('renders assistant answer compactly after vLLM thinking',
        (tester) async {
      const finalText = 'Final answer.';
      final msg = ChatMessage.assistant(
        '<think>planning</think>$finalText',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      await tester.pumpWidget(ConversationMessageTestHarness(message: msg));
      await tester.pump();

      final reasoningBlock = find.byKey(const ValueKey('reasoning-block'));
      final answerText = find.text(finalText, findRichText: true);

      expect(reasoningBlock, findsOneWidget);
      expect(answerText, findsOneWidget);
      final gap = tester.getTopLeft(answerText).dy -
          tester.getBottomLeft(reasoningBlock).dy;
      expect(gap, lessThanOrEqualTo(4));
    });

    testWidgets('removes leading blank lines after Deep Thought component',
        (tester) async {
      const finalText = 'Final answer after thinking.';
      final elements = <ConversationElement>[
        ConversationElement.reasoning('planning'),
        ConversationElement.text('\n\n\n$finalText'),
      ];

      await tester.pumpWidget(ConversationElementWidgetsTestHarness(
        elements: elements,
        assistantText: finalText,
        renderReasoningBlocks: true,
      ));
      await tester.pump();

      final reasoningBlock = find.byKey(const ValueKey('reasoning-block'));
      final answerText = find.text(finalText, findRichText: true);

      expect(reasoningBlock, findsOneWidget);
      expect(answerText, findsOneWidget);
      final gap = tester.getTopLeft(answerText).dy -
          tester.getBottomLeft(reasoningBlock).dy;
      expect(gap, lessThanOrEqualTo(4));
    });
  });

  // -----------------------------------------------------------------------
  // Integration-style regression for the full user-visible failure mode.
  // -----------------------------------------------------------------------
  group('vLLM responses EOF conversation integration', () {
    testWidgets(
        'renders broken /v1/responses tool-call payload as clean error text',
        (tester) async {
      final message = ChatMessage.assistant(
        _vllmResponsesEofPayload,
        turnDone: true,
      );

      await tester.pumpWidget(ConversationMessageTestHarness(message: message));
      await tester.pumpAndSettle();

      expect(
          find.textContaining(_vllmResponsesEofVisibleError), findsOneWidget);
      expect(find.textContaining('function=bash'), findsNothing);
      expect(find.textContaining('parameter=command'), findsNothing);
      expect(
          find.textContaining('git push origin platform/window'), findsNothing);
      expect(find.textContaining('</function>'), findsNothing);
      expect(find.textContaining('</tool_call>'), findsNothing);
    });
  });
}

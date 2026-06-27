// Unit tests for vLLM/qwen3xml tool call XML block stripping in the display.
//
// Validates that raw XML blocks such as <tool_call>...</tool_call>,
// <function=bash>...</function>, and legacy <tool_code>...</tool_code> are
// correctly stripped from assistant text before rendering, both:
//   1. via streamed ChatMessage text elements
//   2. via the display fallback (_normaliseAssistantTextForDisplay in ChatMessage)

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
///   - _normaliseAssistantTextForDisplay in runtime_models_chat.dart
final _toolCallBlockPattern = RegExp(
  r'<tool_call>.*?(?:</tool_call>|$)',
  dotAll: true,
);
final _functionBlockPattern = RegExp(
  r'(?:<function=[^>]+>.*?(?:</function(?:=[^>]*)?>|$)|function=[^>]+>.*?(?:(?:</function(?:=[^>]*)?>(?:</tool_call>)?)|</tool_call>|$)\s*)',
  dotAll: true,
);
final _parameterBlockPattern = RegExp(
  r'(?:<parameter=[^>]+>.*?(?:</parameter(?:=[^>]*)?>|$)|parameter=[^>]+>.*?(?:(?:</parameter(?:=[^>]*)?>(?:</function(?:=[^>]*)?>)?(?:</tool_call>)?)|(?:</function(?:=[^>]*)?>(?:</tool_call>)?)|</tool_call>|$)\s*)',
  dotAll: true,
);
final _danglingCloseTagPattern = RegExp(
  r'</(?:parameter|function)(?:=[^>]*)?>|</tool_call>',
  dotAll: true,
);
final _toolCodeBlockPattern = RegExp(
  r'<tool_code>.*?</tool_code>',
  dotAll: true,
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

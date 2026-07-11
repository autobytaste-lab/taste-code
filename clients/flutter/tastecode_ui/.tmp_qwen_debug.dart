import 'dart:convert';
import 'package:tastecode_ui/main.dart';

void main() {
  const start = '🔧TOOL_CALL_START_9f8e7d6c5b4a3210';
  const end = '🔚TOOL_CALL_END_0123456789abcdef';
  final message = ChatMessage.assistant(
    'before ${start}<function_name>execute_command</function_name>'
    '<parameters>{"command":"ls -la"}</parameters>${end} after',
    toolCallParser: 'qwen-tool-parser',
  );
  print('parser=${message.toolCallParser}');
  print('text=${message.text}');
  print(message.displayElements.map((e) => '${e.kind}:${e.text}:${e.tool?.name}:${e.tool?.input}').toList());
  final re = RegExp(r'🔧TOOL_CALL_START_9f8e7d6c5b4a3210\s*(.*?)\s*🔚TOOL_CALL_END_0123456789abcdef', dotAll: true);
  print('direct matches=${re.allMatches(message.text).length}');
  print(jsonEncode(message.displayElements.map((e)=>e.kind.toString()).toList()));
}

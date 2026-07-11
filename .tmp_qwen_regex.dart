void main() {
  const start = '🔧TOOL_CALL_START_9f8e7d6c5b4a3210';
  const end = '🔚TOOL_CALL_END_0123456789abcdef';
  final text = 'before ${start}<function_name>execute_command</function_name><parameters>{"command":"ls -la"}</parameters>${end} after';
  final re = RegExp(r'🔧TOOL_CALL_START_9f8e7d6c5b4a3210\s*(.*?)\s*🔚TOOL_CALL_END_0123456789abcdef', dotAll: true);
  print(re.allMatches(text).length);
  final m = re.firstMatch(text);
  print(m?.group(1));
}

// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

String terminalPrompt(String cwd) {
  final base = _basename(cwd.trim());
  return base.isEmpty ? '~' : base;
}

String stripAnsiCodes(String input) {
  return input.replaceAll(RegExp(r'\x1B\[[0-9;]*m'), '');
}

List<TextSpan> ansiTextSpans(String input, {required Color fallbackColor}) {
  final spans = <TextSpan>[];
  final matcher = RegExp(r'\x1B\[([0-9;]*)m');
  var cursor = 0;
  var color = fallbackColor;
  var bold = false;

  void appendText(String text) {
    if (text.isEmpty) {
      return;
    }
    spans.add(TextSpan(
      text: text,
      style: TextStyle(
        color: color,
        fontWeight: bold ? _appFontWeight : _appFontWeight,
      ),
    ));
  }

  for (final match in matcher.allMatches(input)) {
    appendText(input.substring(cursor, match.start));
    final codes = (match.group(1) ?? '0')
        .split(';')
        .where((part) => part.trim().isNotEmpty)
        .map((part) => int.tryParse(part) ?? 0);
    for (final code in codes) {
      if (code == 0) {
        color = fallbackColor;
        bold = false;
      } else if (code == 1) {
        bold = true;
      } else if (code == 22) {
        bold = false;
      } else {
        color = _ansiColor(code) ?? color;
      }
    }
    cursor = match.end;
  }
  appendText(input.substring(cursor));
  return spans.isEmpty ? [TextSpan(text: stripAnsiCodes(input))] : spans;
}

Color? _ansiColor(int code) {
  return switch (code) {
    30 || 90 => const Color(0xff6f7787),
    31 || 91 => _red,
    32 || 92 => _green,
    33 || 93 => _yellow,
    34 || 94 => _blue,
    35 || 95 => const Color(0xffc084fc),
    36 || 96 => const Color(0xff67e8f9),
    37 || 97 => _terminalText,
    _ => null,
  };
}

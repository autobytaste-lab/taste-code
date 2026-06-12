import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatThinkingMode', () {
    test('parses known values and falls back to general', () {
      expect(parseChatThinkingMode('general'), ChatThinkingMode.general);
      expect(parseChatThinkingMode('CODING'), ChatThinkingMode.coding);
      expect(parseChatThinkingMode(' precise '), ChatThinkingMode.precise);
      expect(parseChatThinkingMode('unknown'), ChatThinkingMode.general);
      expect(parseChatThinkingMode(''), ChatThinkingMode.general);
    });

    test('exposes labels and stable wire values', () {
      expect(ChatThinkingMode.general.label, 'General');
      expect(ChatThinkingMode.coding.label, 'Coding');
      expect(ChatThinkingMode.precise.label, 'Precise');
      expect(ChatThinkingMode.general.wireValue, 'general');
      expect(ChatThinkingMode.coding.wireValue, 'coding');
      expect(ChatThinkingMode.precise.wireValue, 'precise');
    });

    test('normalizes supported inference parameter aliases', () {
      expect(
        normalizeSupportedInferenceParameters([
          'temperature',
          'topP',
          'top_k',
          'minP',
          'presencePenalty',
          'not_real',
          'temperature',
        ]),
        ['temperature', 'top_p', 'top_k', 'min_p', 'presence_penalty'],
      );
    });

    test('filters preset to supported keys', () {
      final filtered = ChatThinkingMode.coding.filteredInferenceParameters([
        'temperature',
        'top_p',
      ]);

      expect(filtered.keys, ['temperature', 'top_p']);
      expect(filtered['temperature'], isA<double>());
      expect(filtered['top_p'], isA<double>());
    });

    test('empty support list produces no inference parameters', () {
      expect(ChatThinkingMode.precise.filteredInferenceParameters(const []), isEmpty);
    });
  });
}

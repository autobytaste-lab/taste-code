import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/domain/workflow_modes.dart';

void main() {
  test('Feature Manager mode label, icon, and toggle order are defined', () {
    expect(
      tasteCodeUIModeLabel(TasteCodeUIMode.featureManager),
      'Feature Manager',
    );
    expect(
      tasteCodeUIModeTooltip(TasteCodeUIMode.featureManager),
      contains('Feature Manager'),
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.AutoByTaste),
      TasteCodeUIMode.featureManager,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.featureManager),
      TasteCodeUIMode.pluginMcp,
    );
  });

  test('Feature Manager mode turns feature request into skill run command', () {
    expect(
      shouldInjectFeatureManagerPrompt(
        featureManagerMode: true,
        input: 'Add project timeline filters',
        hasAttachments: false,
      ),
      isTrue,
    );
    expect(
      featureManagerModePromptForInput(
        'Add project timeline filters',
        injectFeatureManager: true,
      ),
      '/AutoByTaste run tastecode-feature-manager "Add project timeline filters"',
    );
    expect(
      featureManagerModeDisplayText(
        'Add project timeline filters',
        injectedFeatureManager: true,
      ),
      'feature manager: "Add project timeline filters"',
    );
  });

  test('Feature Manager mode preserves explicit AutoByTaste slash command', () {
    expect(
      shouldInjectFeatureManagerPrompt(
        featureManagerMode: true,
        input: '/AutoByTaste run writing-plans',
        hasAttachments: false,
      ),
      isFalse,
    );
    expect(
      featureManagerModePromptForInput(
        '/AutoByTaste run writing-plans',
        injectFeatureManager: false,
      ),
      '/AutoByTaste run writing-plans',
    );
    expect(
      featureManagerModeDisplayText(
        '/AutoByTaste run writing-plans',
        injectedFeatureManager: false,
      ),
      '/AutoByTaste run writing-plans',
    );
  });
}

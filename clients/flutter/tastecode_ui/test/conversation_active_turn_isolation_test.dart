import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

class _BuildCounter extends StatelessWidget {
  const _BuildCounter({
    required this.label,
    required this.onBuild,
  });

  final String label;
  final VoidCallback onBuild;

  @override
  Widget build(BuildContext context) {
    onBuild();
    return Text(label);
  }
}

void main() {
  testWidgets('active turn revision rebuilds only active row subtree',
      (tester) async {
    final activeTurnRevision = ValueNotifier<int>(0);
    addTearDown(activeTurnRevision.dispose);
    var stableBuilds = 0;
    var activeBuilds = 0;

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ListView(
            children: [
              RepaintBoundary(
                child: _BuildCounter(
                  label: 'completed assistant row',
                  onBuild: () => stableBuilds += 1,
                ),
              ),
              ActiveTurnRevisionBuilder(
                revision: activeTurnRevision,
                childBuilder: (context) => _BuildCounter(
                  label: 'active assistant row',
                  onBuild: () => activeBuilds += 1,
                ),
              ),
            ],
          ),
        ),
      ),
    );

    expect(stableBuilds, 1);
    expect(activeBuilds, 1);

    activeTurnRevision.value += 1;
    await tester.pump();

    expect(stableBuilds, 1);
    expect(activeBuilds, 2);
  });
}

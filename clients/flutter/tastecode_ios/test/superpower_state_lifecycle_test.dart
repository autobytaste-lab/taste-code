import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ios/main.dart';

ProjectAutoByTastetate activeBrainstormingState() {
  return ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': 'context_explored',
    'milestones': {'context_explored': false},
  });
}

void main() {
  test('applyAutoByTasteRestState clears stale errors from successful state',
      () {
    final previous = activeBrainstormingState().withError(
      const AutoByTasteValidationError(
        code: 'AutoByTaste_refresh_failed',
        message: 'AutoByTaste refresh failed',
      ),
    );

    final next = applyAutoByTasteRestState(previous, activeBrainstormingState());

    expect(next.active, isTrue);
    expect(next.lastError, isNull);
  });

  test('preserveAutoByTastetateOnFailure keeps active state and attaches error',
      () {
    final previous = activeBrainstormingState();

    final next = preserveAutoByTastetateOnFailure(
      previous,
      code: 'AutoByTaste_refresh_failed',
      message: 'AutoByTaste refresh failed',
    );

    expect(next.active, isTrue);
    expect(next.skill, 'brainstorming');
    expect(next.lastError?.code, 'AutoByTaste_refresh_failed');
  });

  test('AutoByTaste tab should open for active REST state', () {
    expect(shouldOpenAutoByTasteTabForState(activeBrainstormingState()), isTrue);
    expect(
      shouldOpenAutoByTasteTabForState(const ProjectAutoByTastetate.inactive()),
      isFalse,
    );
  });
}

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ios/main.dart';

ProjectSuperpowerState activeBrainstormingState() {
  return ProjectSuperpowerState.fromJson({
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
  test('applySuperpowerRestState clears stale errors from successful state',
      () {
    final previous = activeBrainstormingState().withError(
      const SuperpowerValidationError(
        code: 'superpower_refresh_failed',
        message: 'Superpower refresh failed',
      ),
    );

    final next = applySuperpowerRestState(previous, activeBrainstormingState());

    expect(next.active, isTrue);
    expect(next.lastError, isNull);
  });

  test('preserveSuperpowerStateOnFailure keeps active state and attaches error',
      () {
    final previous = activeBrainstormingState();

    final next = preserveSuperpowerStateOnFailure(
      previous,
      code: 'superpower_refresh_failed',
      message: 'Superpower refresh failed',
    );

    expect(next.active, isTrue);
    expect(next.skill, 'brainstorming');
    expect(next.lastError?.code, 'superpower_refresh_failed');
  });

  test('superpower tab should open for active REST state', () {
    expect(shouldOpenSuperpowerTabForState(activeBrainstormingState()), isTrue);
    expect(
      shouldOpenSuperpowerTabForState(const ProjectSuperpowerState.inactive()),
      isFalse,
    );
  });
}

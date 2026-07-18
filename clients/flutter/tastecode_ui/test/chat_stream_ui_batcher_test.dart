import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatStreamUiBatcher', () {
    test('coalesces repeated schedules behind the earliest pending flush', () {
      final timers = <_FakeTimer>[];
      final batcher = ChatStreamUiBatcher(
        createTimer: (delay, callback) {
          final timer = _FakeTimer(delay, callback);
          timers.add(timer);
          return timer;
        },
      );
      var flushes = 0;

      batcher.schedule(const Duration(milliseconds: 96), () => flushes++);
      batcher.schedule(const Duration(milliseconds: 120), () => flushes++);

      expect(timers, hasLength(1));
      expect(timers.single.delay, const Duration(milliseconds: 96));
      expect(batcher.isScheduled, isTrue);
      expect(flushes, 0);

      timers.single.fire();

      expect(flushes, 1);
      expect(batcher.isScheduled, isFalse);
    });

    test('replaces a relaxed pending flush with an earlier urgent flush', () {
      final timers = <_FakeTimer>[];
      final batcher = ChatStreamUiBatcher(
        createTimer: (delay, callback) {
          final timer = _FakeTimer(delay, callback);
          timers.add(timer);
          return timer;
        },
      );
      var flushes = 0;

      batcher.schedule(const Duration(milliseconds: 160), () => flushes++);
      batcher.schedule(const Duration(milliseconds: 16), () => flushes++);

      expect(timers, hasLength(2));
      expect(timers.first.cancelled, isTrue);
      expect(timers.last.delay, const Duration(milliseconds: 16));

      timers.first.fire();
      expect(flushes, 0);

      timers.last.fire();
      expect(flushes, 1);
      expect(batcher.isScheduled, isFalse);
    });

    test('flushNow cancels pending work and flushes immediately', () {
      final timers = <_FakeTimer>[];
      final batcher = ChatStreamUiBatcher(
        createTimer: (delay, callback) {
          final timer = _FakeTimer(delay, callback);
          timers.add(timer);
          return timer;
        },
      );
      var flushes = 0;

      batcher.schedule(const Duration(milliseconds: 96), () => flushes++);
      batcher.flushNow(() => flushes++);

      expect(flushes, 1);
      expect(timers.single.cancelled, isTrue);
      expect(batcher.isScheduled, isFalse);

      timers.single.fire();
      expect(flushes, 1);
    });

    test('zero delay schedules terminal-style immediate flush', () {
      final timers = <_FakeTimer>[];
      final batcher = ChatStreamUiBatcher(
        createTimer: (delay, callback) {
          final timer = _FakeTimer(delay, callback);
          timers.add(timer);
          return timer;
        },
      );
      var flushes = 0;

      batcher.schedule(Duration.zero, () => flushes++);

      expect(flushes, 1);
      expect(timers, isEmpty);
      expect(batcher.isScheduled, isFalse);
    });
  });
}

class _FakeTimer implements Timer {
  _FakeTimer(this.delay, this._callback);

  final Duration delay;
  final void Function() _callback;
  bool _cancelled = false;
  var _tick = 0;

  bool get cancelled => _cancelled;

  void fire() {
    if (_cancelled) {
      return;
    }
    _tick += 1;
    _callback();
  }

  @override
  void cancel() {
    _cancelled = true;
  }

  @override
  bool get isActive => !_cancelled;

  @override
  int get tick => _tick;
}

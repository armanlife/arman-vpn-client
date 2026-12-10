import 'package:arman_vpn/core/relay_test.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('relay diagnostic parsers are lenient', () {
    test('mistyped fields become empty values instead of throwing', () {
      final step = RelayTestStep.fromJson({
        'stage': 42,
        'status': null,
        'code': true,
        'detail': 3.5,
        'elapsed_ms': 'fast',
      });
      expect(step.stage, '');
      expect(step.status, 'info');
      expect(step.code, '');
      expect(step.detail, '');
      expect(step.elapsedMs, 0);

      final result = RelayTestResult.fromJson({
        'ok': 'yes',
        'host': 7,
        'total_ms': 'slow',
        'steps': 'not-a-list',
      });
      expect(result.ok, isFalse);
      expect(result.host, '');
      expect(result.totalMs, 0);
      expect(result.steps, isEmpty);
    });

    test('well-formed payloads parse as before', () {
      final result = RelayTestResult.fromJson({
        'ok': true,
        'host': 'relay.example',
        'total_ms': 1234,
        'steps': [
          {
            'stage': 'connect',
            'status': 'ok',
            'code': '',
            'detail': 'connected',
            'elapsed_ms': 40,
          },
          'not-a-map',
          {'stage': 'auth', 'elapsed_ms': 9},
        ],
      });
      expect(result.ok, isTrue);
      expect(result.host, 'relay.example');
      expect(result.totalMs, 1234);
      expect(result.steps, hasLength(2));
      expect(result.steps.first.logLine, contains('[connect] connected'));
      expect(result.steps.last.status, 'info');
    });

    test('events with mistyped payloads decode to null', () {
      final event = RelayTestEvent.fromJson({'step': 'nope', 'result': 5});
      expect(event.step, isNull);
      expect(event.result, isNull);
    });
  });
}

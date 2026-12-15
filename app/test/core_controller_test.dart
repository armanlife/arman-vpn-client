import 'package:flutter_test/flutter_test.dart';
import 'package:arman_vpn/core/core_api.dart';
import 'package:arman_vpn/core/core_controller.dart';
import 'package:arman_vpn/core/models.dart';

/// A core whose next [failNext] reads fail as if the connection dropped,
/// whose next [errorNext] status reads answer an API error, and whose
/// next [accountsFailNext] account reads fail the same way.
class _FlakyApi implements CoreApi {
  int failNext = 0;
  int errorNext = 0;
  int accountsFailNext = 0;
  String phase = 'off';

  @override
  Future<CoreStatus> status() async {
    if (failNext > 0) {
      failNext--;
      throw const CoreUnavailable(CoreProblem.notAnswering, 'connection reset');
    }
    if (errorNext > 0) {
      errorNext--;
      throw const CoreApiException(500, 'wedged');
    }
    return CoreStatus.fromJson({
      'state': {'phase': phase, 'message': 'Proxy off'},
    });
  }

  @override
  Future<AccountList> accounts() async {
    if (accountsFailNext > 0) {
      accountsFailNext--;
      throw const CoreApiException(500, 'accounts wedged');
    }
    return AccountList.fromJson({});
  }

  @override
  void close() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// A running core whose auto-connect tests the connection; it counts the
/// app's own tests.
class _AutoConnectingApi implements CoreApi {
  int tests = 0;
  bool autoConnecting = true;

  @override
  Future<CoreStatus> status() async => CoreStatus.fromJson({
    'state': {'phase': 'running', 'message': 'Proxy running'},
    'system_proxy': 'set',
    'system_proxy_supported': true,
    'auto_connecting': autoConnecting,
  });

  @override
  Future<ConnectionTest> test() async {
    tests++;
    return ConnectionTest.fromJson({'ok': false});
  }

  @override
  Future<AccountList> accounts() async => AccountList.fromJson({});

  @override
  void close() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// A running core whose last test passed [age] ago; it counts the measurements
/// of the delay.
class _DelayApi implements CoreApi {
  _DelayApi(this.responseMs, this.age);

  final int responseMs;
  final Duration age;
  bool passed = true;
  int delays = 0;

  @override
  Future<CoreStatus> status() async => CoreStatus.fromJson({
    'state': {'phase': 'running', 'message': 'Proxy running'},
    'proxy': <String, Object?>{},
    'last_test': {
      'ok': passed,
      'at': DateTime.now().subtract(age).toUtc().toIso8601String(),
      'response_ms': responseMs,
    },
  });

  @override
  Future<void> delay() async => delays++;

  @override
  Future<void> retry() async {}

  @override
  Future<AccountList> accounts() async => AccountList.fromJson({});

  @override
  void close() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  group('the delay is measured again', () {
    Future<int> measured(
      _DelayApi api, {
      bool onScreen = true,
      bool cameToFront = false,
    }) async {
      final core = CoreController(
        () async => api,
        pollInterval: const Duration(hours: 1),
      )..onScreen = onScreen;
      await core.refresh();
      if (cameToFront) {
        await core.retryNow();
        await core.refresh();
      }
      await Future<void>.delayed(const Duration(milliseconds: 10));
      core.dispose();
      return api.delays;
    }

    const old = Duration(minutes: 2);

    test('while a high one is on the screen', () async {
      expect(await measured(_DelayApi(1500, const Duration(seconds: 15))), 1);
    });

    test('not at once', () async {
      expect(await measured(_DelayApi(1500, const Duration(seconds: 1))), 0);
    });

    test('not while the app is off the screen', () async {
      final api = _DelayApi(1500, old);
      expect(await measured(api, onScreen: false), 0);
    });

    test('a good one only when the app comes back to the front', () async {
      expect(await measured(_DelayApi(150, old)), 0);
      expect(await measured(_DelayApi(150, old), cameToFront: true), 1);
      final fresh = _DelayApi(150, const Duration(seconds: 15));
      expect(await measured(fresh, cameToFront: true), 0);
    });

    test('not after a failed test', () async {
      final api = _DelayApi(1500, old)..passed = false;
      expect(await measured(api), 0);
    });
  });

  // The core's auto-connect tests by itself; the app adds none meanwhile.
  test('no tests of its own while the core auto-connects', () async {
    final api = _AutoConnectingApi();
    final core = CoreController(
      () async => api,
      pollInterval: const Duration(hours: 1),
    );
    await core.refresh();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(core.status?.autoConnecting, isTrue);
    expect(api.tests, 0);

    api.autoConnecting = false;
    await core.refresh();
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(api.tests, 1, reason: 'unconfirmed once auto-connect is over');
    core.dispose();
  });

  // Android closes the app's connections when the phone's network goes
  // away; one failed read must not show the core as lost.
  test('one failed read is retried before the core counts as lost', () async {
    final api = _FlakyApi();
    final core = CoreController(
      () async => api,
      pollInterval: const Duration(hours: 1),
    );
    await core.refresh();
    expect(core.unavailable, isNull);

    api.failNext = 1;
    await core.refresh();
    expect(core.unavailable, isNull, reason: 'a single failure is retried');
    await core.refresh();
    expect(core.unavailable, isNull);

    api.failNext = 2;
    await core.refresh();
    await core.refresh();
    expect(core.unavailable?.problem, CoreProblem.notAnswering);
    await core.refresh();
    expect(core.unavailable, isNull, reason: 'it answers again');
    core.dispose();
  });

  // A core that stays up but only answers errors must not leave the last
  // status showing as current forever.
  test('repeated API errors do not leave a stale connected state', () async {
    final api = _FlakyApi();
    final core = CoreController(
      () async => api,
      pollInterval: const Duration(hours: 1),
    );
    await core.refresh();
    expect(core.unavailable, isNull);
    expect(core.connected, isTrue);

    api.errorNext = 1;
    await core.refresh();
    expect(core.unavailable, isNull, reason: 'a single error is retried');
    await core.refresh();
    expect(core.unavailable, isNull);

    api.errorNext = 2;
    await core.refresh();
    await core.refresh();
    expect(core.unavailable?.problem, CoreProblem.notAnswering);
    expect(core.connected, isFalse);

    await core.refresh();
    expect(core.unavailable, isNull, reason: 'it answers again');
    core.dispose();
  });

  // When the status read succeeds but the accounts read fails, neither
  // half of the new pair is shown.
  test('a failed accounts read does not half-update the status', () async {
    final api = _FlakyApi();
    final core = CoreController(
      () async => api,
      pollInterval: const Duration(hours: 1),
    );
    await core.refresh();
    expect(core.status?.state.phase, Phase.off);

    api.phase = 'running';
    api.accountsFailNext = 1;
    await core.refresh(accountsToo: true);
    expect(
      core.status?.state.phase,
      Phase.off,
      reason: 'status not half-applied',
    );
    expect(core.unavailable, isNull, reason: 'one failure is retried');

    await core.refresh(accountsToo: true);
    expect(core.status?.state.phase, Phase.running);
    core.dispose();
  });
}

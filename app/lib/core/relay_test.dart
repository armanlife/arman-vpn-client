// Lenient field reads, as in models.dart: a mistyped field becomes the
// empty value, so a newer core never crashes the diagnostic tool.
String _str(Object? v) => v is String ? v : '';

int _int(Object? v) => v is num ? v.toInt() : 0;

/// One sanitized diagnostic line emitted by the core, in elapsed time order.
class RelayTestStep {
  RelayTestStep.fromJson(Map<String, Object?> j)
    : stage = _str(j['stage']),
      status = _str(j['status']).isEmpty ? 'info' : _str(j['status']),
      code = _str(j['code']),
      detail = _str(j['detail']),
      elapsedMs = _int(j['elapsed_ms']);

  final String stage;
  final String status;
  final String code;
  final String detail;
  final int elapsedMs;

  String get logLine =>
      '${(elapsedMs / 1000).toStringAsFixed(2)}s  ${status.toUpperCase().padRight(7)}  [$stage${code.isEmpty ? '' : ': $code'}] $detail';
}

class RelayTestResult {
  RelayTestResult.fromJson(Map<String, Object?> j)
    : ok = j['ok'] == true,
      host = _str(j['host']),
      totalMs = _int(j['total_ms']),
      steps = [
        for (final step in (j['steps'] is List ? j['steps'] as List : const []))
          if (step is Map<String, Object?>) RelayTestStep.fromJson(step),
      ];

  final bool ok;
  final String host;
  final int totalMs;
  final List<RelayTestStep> steps;
}

class RelayTestEvent {
  RelayTestEvent.fromJson(Map<String, Object?> j)
    : step = switch (j['step']) {
        final Map<String, Object?> step => RelayTestStep.fromJson(step),
        _ => null,
      },
      result = switch (j['result']) {
        final Map<String, Object?> result => RelayTestResult.fromJson(result),
        _ => null,
      };

  final RelayTestStep? step;
  final RelayTestResult? result;
}

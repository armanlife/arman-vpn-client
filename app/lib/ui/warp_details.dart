import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../core/core_controller.dart';
import '../core/models.dart';
import '../l10n/app_localizations.dart';
import 'widgets.dart';

/// What WARP is doing, under its switch: a card with its state, the way
/// the connection takes (this network's operator, WARP's Cloudflare data
/// center, the country sites see), a test, and its engine's last log lines.
/// Read again every few seconds while shown.
class WarpDetails extends StatefulWidget {
  const WarpDetails({
    super.key,
    required this.core,
  });

  final CoreController core;

  /// network.warp_only, and how it is changed (null while saving).
  @override
  State<WarpDetails> createState() => _WarpDetailsState();
}

class _WarpDetailsState extends State<WarpDetails> {
  WarpInfo? _info;
  Timer? _timer;
  bool _testing = false;
  WarpTest? _test;
  String _testError = '';

  /// How long a test's result stays: the path it found, or why it failed.
  static const testShown = Duration(seconds: 60);
  Timer? _hideTest;

  @override
  void initState() {
    super.initState();
    _read();
    _timer = Timer.periodic(const Duration(seconds: 3), (_) => _read());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _hideTest?.cancel();
    super.dispose();
  }

  Future<void> _read() async {
    try {
      final info = await widget.core.call((api) => api.warp());
      if (mounted) setState(() => _info = info);
    } catch (_) {
      // The core is restarting, or older: the page keeps what it showed.
    }
  }

  Future<void> _runTest() async {
    _hideTest?.cancel();
    setState(() {
      _testing = true;
      _test = null;
      _testError = '';
    });
    try {
      final result = await widget.core.call((api) => api.warpTest());
      if (mounted) setState(() => _test = result);
    } catch (e) {
      if (mounted) setState(() => _testError = '$e');
    } finally {
      if (mounted) setState(() => _testing = false);
      _hideTest = Timer(testShown, () {
        if (!mounted) return;
        setState(() {
          _test = null;
          _testError = '';
        });
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final info = _info;
    if (info == null) return const SizedBox.shrink();
    if (!info.available) {
      return _StateCard(
        icon: Icons.cloud_off_rounded,
        title: l.warpUnavailable,
        tone: _Tone.off,
      );
    }
    final exit = widget.core.status?.exit;
    final test = _test;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (info.on || info.only) ...[
          FilledButton.tonalIcon(
            onPressed: _testing ? null : _runTest,
            icon: _testing
                ? const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.speed_rounded),
            label: Text(_testing ? l.warpTesting : l.warpTest),
          ),
          if (test != null && test.ok) ...[
            const SizedBox(height: 12),
            // The way, shown once tested: with where WARP itself comes out
            // (usually Cloudflare's Iranian address, which services that
            // block Iran refuse), then Mozilla's exit.
            _Path(info: info, test: test, exit: info.active ? exit : null),
          ] else if (test != null || _testError.isNotEmpty) ...[
            const SizedBox(height: 12),
            _StateCard(
              icon: Icons.error_outline_rounded,
              title: l.warpTestFailed,
              // Why, in the core's few English words.
              detail: test?.error.isNotEmpty == true ? test!.error : _testError,
              tone: _Tone.bad,
            ),
          ],
          if (info.lines.isNotEmpty) ...[
            const SizedBox(height: 14),
            _Log(
              lines: info.lines,
              onClear: () async {
                try {
                  await widget.core.call((api) => api.clearWarpLog());
                } catch (_) {}
                await _read();
              },
            ),
          ],
        ],
      ],
    );
  }
}

enum _Tone { good, busy, off, bad }

/// WARP's state: an icon in a circle and one line, coloured by how it is.
class _StateCard extends StatelessWidget {
  const _StateCard({
    required this.icon,
    required this.title,
    this.detail = '',
    required this.tone,
  });

  final IconData icon;
  final String title;

  /// A line under the title (why it failed), left to right.
  final String detail;
  final _Tone tone;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = switch (tone) {
      _Tone.good => warpOrange,
      _Tone.busy => scheme.primary,
      _Tone.bad => scheme.error,
      _Tone.off => scheme.onSurfaceVariant,
    };
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: tone == _Tone.off
            ? scheme.surfaceContainerHigh
            : color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(16),
      ),
      child: Row(
        children: [
          Container(
            width: 42,
            height: 42,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.16),
              shape: BoxShape.circle,
            ),
            child: Icon(icon, color: color),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: tone == _Tone.off ? null : color,
                  ),
                ),
                if (detail.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    detail,
                    textDirection: TextDirection.ltr,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// The way the connection takes, as the WARP test found it, as steps down
/// a line: this network's operator, WARP's Cloudflare data center, the
/// country WARP itself comes out in ([test]), and the country sites see
/// ([exit], while WARP carries the connections). The steps the connection
/// goes through now are in colour.
class _Path extends StatelessWidget {
  const _Path({required this.info, required this.test, required this.exit});

  final WarpInfo info;
  final WarpTest test;
  final ExitInfo? exit;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final theme = Theme.of(context);
    final (operator, asn) = _splitOperator(info.network);
    final exit = this.exit;
    final steps = [
      _Step(
        flag: info.networkCountry,
        icon: Icons.cell_tower_rounded,
        label: l.warpNetwork,
        value: operator.isEmpty ? '—' : operator,
        detail: asn,
        lit: true,
      ),
      _Step(
        flag: warpPlace,
        icon: Icons.cloud_rounded,
        label: 'WARP',
        value: info.colo.isNotEmpty
            ? info.coloName
            : test.colo.isNotEmpty
            ? cloudflarePlace(test.coloCity, test.colo)
            : '—',
        detail: info.latency,
        lit: true,
        color: warpOrange,
      ),
      _Step(
        flag: test.country,
        icon: Icons.logout_rounded,
        label: l.warpExit,
        value: test.country.isEmpty ? '—' : countryName(l, test.country),
        detail: [
          l.milliseconds(test.ms),
          if (test.ip.isNotEmpty) test.ip,
        ].join(' · '),
        lit: true,
        color: warpOrange,
      ),
      if (exit != null && exit.countryCode.isNotEmpty)
        _Step(
          flag: exit.countryCode,
          icon: Icons.public_rounded,
          label: l.warpSitesSee,
          value: countryName(l, exit.countryCode, exit.countryName),
          detail: exit.city,
          lit: true,
        ),
    ];
    return Container(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            l.warpPath,
            style: theme.textTheme.titleSmall?.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 12),
          for (var i = 0; i < steps.length; i++)
            _StepRow(step: steps[i], last: i == steps.length - 1),
        ],
      ),
    );
  }

  /// "Iran Telecommunication Company PJS (AS58224)" is the name and the AS.
  static (String, String) _splitOperator(String network) {
    final at = network.lastIndexOf(' (AS');
    if (at < 0 || !network.endsWith(')')) return (network, '');
    return (
      network.substring(0, at),
      network.substring(at + 2, network.length - 1),
    );
  }
}

/// One step of the path: a flag (or an icon), what it is, and its name.
class _Step {
  const _Step({
    this.flag = '',
    required this.icon,
    required this.label,
    required this.value,
    this.detail = '',
    required this.lit,
    this.color,
  });

  final String flag;
  final IconData icon;
  final String label;
  final String value;
  final String detail;

  /// The connection goes through this step now.
  final bool lit;

  /// The step's own colour when lit (WARP's orange); the theme's otherwise.
  final Color? color;
}

/// A step with its marker, and the line down to the next one.
class _StepRow extends StatelessWidget {
  const _StepRow({required this.step, required this.last});

  final _Step step;
  final bool last;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = step.lit ? step.color ?? scheme.primary : scheme.outline;
    final marker = step.flag.isNotEmpty
        ? ClipRRect(
            borderRadius: BorderRadius.circular(4),
            child: CountryFlag(code: step.flag, width: 34),
          )
        : Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.14),
              shape: BoxShape.circle,
            ),
            child: Icon(step.icon, size: 19, color: color),
          );
    return IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(
            width: 34,
            child: Column(
              children: [
                marker,
                if (!last)
                  Expanded(
                    child: Container(
                      width: 2,
                      margin: const EdgeInsets.symmetric(vertical: 4),
                      decoration: BoxDecoration(
                        color: color.withValues(alpha: 0.35),
                        borderRadius: BorderRadius.circular(1),
                      ),
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Padding(
              padding: EdgeInsets.only(bottom: last ? 0 : 14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    step.label,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 1),
                  Text(
                    step.value,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                      color: step.lit ? null : scheme.onSurfaceVariant,
                    ),
                  ),
                  if (step.detail.isNotEmpty)
                    Text(
                      step.detail,
                      textDirection: TextDirection.ltr,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// The engine's last log lines, newest at the bottom, with a copy button.
class _Log extends StatelessWidget {
  const _Log({required this.lines, required this.onClear});

  final List<String> lines;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsetsDirectional.fromSTEB(14, 4, 4, 0),
            child: Row(
              children: [
                Icon(
                  Icons.receipt_long_rounded,
                  size: 18,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    l.warpLog,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
                // Copy first, Clear at the end.
                IconButton(
                  tooltip: l.warpLogCopy,
                  icon: const Icon(Icons.copy_rounded, size: 18),
                  onPressed: () {
                    Clipboard.setData(ClipboardData(text: lines.join('\n')));
                    showToast(context, l.logsCopied);
                  },
                ),
                IconButton(
                  tooltip: l.warpLogClear,
                  icon: const Icon(Icons.delete_outline_rounded, size: 18),
                  onPressed: onClear,
                ),
              ],
            ),
          ),
          Container(
            constraints: const BoxConstraints(maxHeight: 220),
            margin: const EdgeInsets.fromLTRB(8, 0, 8, 8),
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: scheme.surface,
              borderRadius: BorderRadius.circular(10),
            ),
            child: SingleChildScrollView(
              reverse: true,
              child: SelectableText(
                lines.join('\n'),
                textDirection: TextDirection.ltr,
                style: theme.textTheme.bodySmall?.copyWith(
                  fontFamily: 'monospace',
                  height: 1.4,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

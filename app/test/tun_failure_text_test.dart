import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:arman_vpn/core/tun_service.dart';
import 'package:arman_vpn/l10n/app_localizations.dart';
import 'package:arman_vpn/ui/connection_mode.dart';

void main() {
  final l = lookupAppLocalizations(const Locale('en'));

  test('coded TUN failures are worded in full', () {
    final missing = tunServiceFailureText(
      l,
      const TunServiceFailed(
        '/x/arman-vpn-tun is missing',
        code: 'missing-executable',
        detail: '/x/arman-vpn-tun',
      ),
      installing: true,
    );
    expect(missing, 'The TUN service program is missing: /x/arman-vpn-tun');

    final unavailable = tunServiceFailureText(
      l,
      const TunServiceFailed(
        'the TUN mode is not available here',
        code: 'unavailable-here',
      ),
      installing: false,
    );
    expect(unavailable, 'TUN mode is not available here.');
  });

  test('the service own words stay the detail', () {
    final failed = TunServiceFailed('boom');
    expect(
      tunServiceFailureText(l, failed, installing: true),
      "Couldn't install the TUN service: boom",
    );
    expect(
      tunServiceFailureText(l, failed, installing: false),
      "Couldn't remove the TUN service: boom",
    );
  });
}

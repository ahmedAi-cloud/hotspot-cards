import 'package:flutter_test/flutter_test.dart';
import 'package:hotspot_manager/terminal_screen.dart';

void main() {
  group('تنبيه الأوامر الخطيرة', () {
    for (final c in [
      'reboot',
      'sh -c reboot',
      'echo \$(reboot)',
      'cp /tmp/x /etc/config/network',
      'mv /tmp/f /etc/config/opennds',
      'dd if=/dev/zero of=/etc/config/net',
      'echo hi > /etc/config/net',
      'uci set network.lan.ipaddr=1.2.3.4',
      'sed -i s/a/b/ /etc/config/network',
      'rm -rf /tmp/x',
      '/etc/init.d/opennds stop',
    ]) {
      test('بينبّه: \$c', () => expect(riskyCommand(c), isTrue));
    }

    for (final c in [
      'logread',
      'ndsctl status',
      'cat /etc/config/opennds',
      'grep -c . /etc/config/network',
      'ip -4 neigh show',
      'df -h',
    ]) {
      test('مابينبّهش: \$c', () => expect(riskyCommand(c), isFalse));
    }
  });
}

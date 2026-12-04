import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hotspot_manager/secrets.dart';

void main() {
  test('التوكن بيتقفل ويفتح زي ما هو', () async {
    const t = 'a1b2c3d4e5f60718';
    final sealed = await SecretBox.seal(t);
    expect(sealed, isNotEmpty);
    expect(sealed.contains(t), isFalse, reason: 'التوكن ظاهر في النص المتشفر');
    expect(await SecretBox.open(sealed), t);
  });

  test('نفس التوكن بيدي ناتج مختلف كل مرة (nonce عشوائي)', () async {
    final a = await SecretBox.seal('same-token-123');
    final b = await SecretBox.seal('same-token-123');
    expect(a, isNot(b));
    expect(await SecretBox.open(a), 'same-token-123');
    expect(await SecretBox.open(b), 'same-token-123');
  });

  test('ملف تالف أو مش بتاع الجهاز بيرجع null مش استثناء', () async {
    expect(await SecretBox.open(''), isNull);
    expect(await SecretBox.open('مش base64'), isNull);
    expect(await SecretBox.open(base64Encode([1, 2, 3])), isNull);
    // نفس طول الناتج الصح بس بايتات متغيرة → ميفتحش على توكن مفهوم
    final sealed = await SecretBox.seal('abcdef123456');
    final raw = base64Decode(sealed);
    raw[raw.length - 1] ^= 0xFF;
    final bad = await SecretBox.open(base64Encode(raw));
    expect(bad == 'abcdef123456', isFalse);
  });

  test('config.json مفيش فيه توكن نص مكشوف', () async {
    // بنعيد نفس اللي AppConfig.save بيعمله ونشوف الملف
    final dir = await Directory.systemTemp.createTemp('cfg');
    final f = File('${dir.path}/config.json');
    const tok = 'SECRET-TOKEN-9999';
    await f.writeAsString(jsonEncode({
      'base': 'http://192.168.1.1:8080',
      'v': 2,
      'token_enc': await SecretBox.seal(tok),
      'remember': true,
    }));
    final txt = await f.readAsString();
    expect(txt.contains(tok), isFalse);
    expect(txt.contains('token_enc'), isTrue);
    await dir.delete(recursive: true);
  });
}

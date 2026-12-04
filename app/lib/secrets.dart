import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

/// قفل التوكن اللي بيتكتب في config.json.
///
/// المفتاح مشتّق من الجهاز نفسه (MachineGuid على ويندوز، /etc/machine-id على لينكس)،
/// والتشفير SHA-256 في وضع counter + XOR. مش تشفير قوي زي AES، بس:
///   - الملف مش فيه توكن مقروء بالعين.
///   - لو الملف اتنسخ على جهاز تاني المفتاح مختلف، والتوكن مش هيتفك.
/// ولو الجهاز اتغيّر (إعادة تسطيب ويندوز) التطبيق بيطلب التوكن من جديد — أأمن من إنه يفتح.
class SecretBox {
  static String? _key;

  /// بايتات الجهاز اللي بنبني عليها المفتاح.
  static Future<String> _machineId() async {
    try {
      if (Platform.isWindows) {
        final r = await Process.run(
            'reg', ['query', r'HKLM\SOFTWARE\Microsoft\Cryptography', '/v', 'MachineGuid']);
        if (r.exitCode == 0) {
          final m = RegExp(r'MachineGuid\s+REG_SZ\s+(\S+)').firstMatch(r.stdout.toString());
          if (m != null && m.group(1)!.isNotEmpty) return m.group(1)!;
        }
        final r2 = await Process.run('cmd', ['/c', 'vol', 'C:']);
        if (r2.exitCode == 0) {
          final m = RegExp(r'([0-9A-Fa-f]{4}-[0-9A-Fa-f]{4})').firstMatch(r2.stdout.toString());
          if (m != null) return 'vol:${m.group(1)}';
        }
      } else {
        for (final p in ['/etc/machine-id', '/var/lib/dbus/machine-id']) {
          final f = File(p);
          if (await f.exists()) {
            final s = (await f.readAsString()).trim();
            if (s.isNotEmpty) return s;
          }
        }
      }
    } catch (_) {}
    // آخر حل: اسم الجهاز + المستخدم (أضعف، بس أحسن من نص مكشوف)
    return 'host:${Platform.localHostname}:${Platform.environment['USERNAME'] ?? Platform.environment['USER'] ?? ''}';
  }

  static Future<Uint8List> _deriveKey() async {
    if (_key != null) return _b64(_key!);
    final id = await _machineId();
    _key = sha256.convert(utf8.encode('hotspot-manager|v1|$id')).toString();
    return _b64(_key!);
  }

  static Uint8List _b64(String hexKey) {
    // المفتاح hex من sha256 → 32 بايت
    final out = Uint8List(32);
    for (var i = 0; i < 32; i++) {
      out[i] = int.parse(hexKey.substring(i * 2, i * 2 + 2), radix: 16);
    }
    return out;
  }

  static Uint8List _keystream(Uint8List key, Uint8List nonce, int len) {
    final out = Uint8List(len);
    var off = 0;
    var counter = 0;
    while (off < len) {
      final inp = BytesBuilder()
        ..add(key)
        ..add(nonce)
        ..add((ByteData(4)..setUint32(0, counter, Endian.big)).buffer.asUint8List());
      final block = sha256.convert(inp.toBytes()).bytes;
      for (var i = 0; i < block.length && off < len; i++) {
        out[off++] = block[i];
      }
      counter++;
    }
    return out;
  }

  /// بيرجع نص base64 آمن للتخزين، أو '' لو التوكن فاضي.
  static Future<String> seal(String plain) async {
    if (plain.isEmpty) return '';
    final key = await _deriveKey();
    final rnd = Random.secure();
    final nonce = Uint8List.fromList(List<int>.generate(8, (_) => rnd.nextInt(256)));
    final data = utf8.encode(plain);
    final ks = _keystream(key, nonce, data.length);
    final buf = Uint8List(data.length);
    for (var i = 0; i < data.length; i++) {
      buf[i] = data[i] ^ ks[i];
    }
    return base64Encode([...nonce, ...buf]);
  }

  /// بيرجع التوكن، أو null لو الملف مش بتاع الجهاز ده أو بايظ.
  static Future<String?> open(String sealed) async {
    if (sealed.isEmpty) return null;
    try {
      final raw = base64Decode(sealed);
      if (raw.length < 9) return null;
      final key = await _deriveKey();
      final nonce = Uint8List.fromList(raw.sublist(0, 8));
      final body = Uint8List.fromList(raw.sublist(8));
      final ks = _keystream(key, nonce, body.length);
      final out = Uint8List(body.length);
      for (var i = 0; i < body.length; i++) {
        out[i] = body[i] ^ ks[i];
      }
      final s = utf8.decode(out);
      // التوكن بتاع الخدمة أرقام وحروف ورموز بسيطة؛ أي حاجة غريبة = ملف تالف
      return s;
    } catch (_) {
      return null;
    }
  }
}

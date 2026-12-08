import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:hotspot_manager/api.dart';

http.Response _json(Object body) => http.Response.bytes(utf8.encode(jsonEncode(body)), 200,
    headers: {'content-type': 'application/json; charset=utf-8'});

Map<String, dynamic> _card(String code) => {
      'code': code,
      'profile_id': 'p1',
      'profile_name': '1 جيجا / 3 أيام',
      'batch': 'دفعة',
      'note': '',
      'status': 'expired',
      'first_used': 1765000000,
      'used_sec': 3600,
      'used_bytes': 1024,
      'remain_sec': 0,
      'remain_bytes': 0,
      'expires_at': 0,
    };

void main() {
  test('مسح المنتهية بيمسح المنتهية بس', () async {
    final expired = {'A1', 'A2'};
    final deleted = <String>[];
    final client = MockClient((req) async {
      if (req.method == 'GET' && req.url.path == '/api/cards') {
        final list =
            req.url.queryParameters['status'] == 'expired' ? expired.toList() : <String>[];
        return _json({
          'ok': true,
          'total': list.length,
          'cards': [for (final c in list) _card(c)],
        });
      }
      if (req.method == 'DELETE') {
        final code = req.url.pathSegments.last;
        deleted.add(code);
        expired.remove(code);
        return _json({'ok': true});
      }
      return _json({'ok': true});
    });

    await http.runWithClient(() async {
      final api = Api(base: 'http://x', token: 't');
      final r = await api.deleteExpired();
      expect(r.deleted, 2);
      expect(r.failed, 0);
    }, () => client);
    expect(deleted.toSet(), {'A1', 'A2'});
    expect(expired, isEmpty);
  });

  test('لو الحذف بيرفض، بيقف بدل ما يلف على الفاضي', () async {
    var attempts = 0;
    final client = MockClient((req) async {
      attempts++;
      if (req.method == 'GET') {
        return _json({
          'ok': true,
          'total': 1,
          'cards': [_card('BAD1')],
        });
      }
      return http.Response('{"ok":false}', 500);
    });

    await http.runWithClient(() async {
      final api = Api(base: 'http://x', token: 't');
      final r = await api.deleteExpired();
      expect(r.deleted, 0);
      expect(r.failed, greaterThan(0));
    }, () => client);
    // لفة واحدة بس: طلب قائمة + محاولة حذف
    expect(attempts, lessThanOrEqualTo(4));
  });
}

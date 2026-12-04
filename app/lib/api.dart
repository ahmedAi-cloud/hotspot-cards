import 'dart:convert';

import 'package:http/http.dart' as http;

import 'models.dart';

class ApiException implements Exception {
  final String message;
  ApiException(this.message);
  @override
  String toString() => message;
}

class PingResult {
  final String version;
  final bool ndsOk;
  final String ndsError;
  final Stats stats;
  final HotspotSettings settings;
  PingResult(this.version, this.ndsOk, this.ndsError, this.stats, this.settings);
}

class Api {
  String base;
  String token;

  Api({required this.base, required this.token});

  Map<String, String> get _headers => {
        'X-Token': token,
        'Content-Type': 'application/json; charset=utf-8',
      };

  Uri _uri(String path, [Map<String, String>? query]) {
    var b = base.trim();
    while (b.endsWith('/')) {
      b = b.substring(0, b.length - 1);
    }
    if (b.isEmpty) {
      throw ApiException('اكتب عنوان الجهاز الأول');
    }
    if (!b.startsWith('http://') && !b.startsWith('https://')) {
      b = 'http://$b';
    }
    final uri = Uri.parse('$b$path');
    if (query == null || query.isEmpty) return uri;
    return uri.replace(queryParameters: {...uri.queryParameters, ...query});
  }

  Future<Map<String, dynamic>> _send(
    String method,
    String path, {
    Map<String, dynamic>? body,
    Map<String, String>? query,
  }) async {
    final uri = _uri(path, query);
    http.Response res;
    try {
      Future<http.Response> fut;
      switch (method) {
        case 'GET':
          fut = http.get(uri, headers: _headers);
          break;
        case 'POST':
          fut = http.post(uri, headers: _headers, body: jsonEncode(body ?? {}));
          break;
        case 'PUT':
          fut = http.put(uri, headers: _headers, body: jsonEncode(body ?? {}));
          break;
        default:
          fut = http.delete(uri, headers: _headers);
      }
      res = await fut.timeout(const Duration(seconds: 15));
    } on ApiException {
      rethrow;
    } catch (e) {
      throw ApiException('مش قادر أوصل للجهاز. اتأكد من العنوان والشبكة. ($e)');
    }
    Map<String, dynamic> data;
    try {
      final decoded = jsonDecode(utf8.decode(res.bodyBytes));
      data = (decoded as Map).cast<String, dynamic>();
    } catch (_) {
      throw ApiException('رد غير مفهوم من الجهاز (${res.statusCode})');
    }
    if (res.statusCode >= 400 || data['ok'] == false) {
      throw ApiException((data['error'] ?? 'خطأ ${res.statusCode}').toString());
    }
    return data;
  }

  Future<PingResult> ping() async {
    final d = await _send('GET', '/api/ping');
    return PingResult(
      (d['version'] ?? '').toString(),
      d['nds_ok'] == true,
      (d['nds_error'] ?? '').toString(),
      Stats.fromJson(((d['stats'] ?? {}) as Map).cast<String, dynamic>()),
      HotspotSettings.fromJson(((d['settings'] ?? {}) as Map).cast<String, dynamic>()),
    );
  }

  Future<List<ProfileEntry>> profiles() async {
    final d = await _send('GET', '/api/profiles');
    final list = (d['profiles'] as List?) ?? [];
    return list
        .map((e) => ProfileEntry(
              Profile.fromJson(((e as Map)['profile'] as Map).cast<String, dynamic>()),
              (e['cards'] as num?)?.toInt() ?? 0,
            ))
        .toList();
  }

  Future<Profile> saveProfile(Profile p) async {
    final d = p.id.isEmpty
        ? await _send('POST', '/api/profiles', body: p.toJson())
        : await _send('PUT', '/api/profiles/${p.id}', body: p.toJson());
    return Profile.fromJson(((d['profile'] ?? {}) as Map).cast<String, dynamic>());
  }

  Future<void> deleteProfile(String id) => _send('DELETE', '/api/profiles/$id');

  Future<List<CardItem>> cards({
    String q = '',
    String status = 'all',
    String profile = 'all',
    int limit = 300,
    int offset = 0,
  }) async {
    final d = await _send('GET', '/api/cards', query: {
      'q': q,
      'status': status,
      'profile': profile,
      'limit': '$limit',
      'offset': '$offset',
    });
    final list = (d['cards'] as List?) ?? [];
    return list.map((e) => CardItem.fromJson((e as Map).cast<String, dynamic>())).toList();
  }

  /// كل كروت دفعة معينة — لإعادة الطبع من غير ما الأكواد تفضل في الذاكرة
  Future<List<CardItem>> cardsByBatch(String batch) async {
    final d = await _send('GET', '/api/cards/batch/${Uri.encodeComponent(batch)}');
    final list = (d['cards'] as List?) ?? [];
    return list.map((e) => CardItem.fromJson((e as Map).cast<String, dynamic>())).toList();
  }

  Future<int> cardsTotal({String q = '', String status = 'all', String profile = 'all'}) async {
    final d = await _send('GET', '/api/cards', query: {
      'q': q,
      'status': status,
      'profile': profile,
      'limit': '1',
    });
    return (d['total'] as num?)?.toInt() ?? 0;
  }

  Future<List<String>> generateCards({
    required String profileId,
    required int count,
    required String batch,
    required String note,
    required int codeLen,
  }) async {
    final d = await _send('POST', '/api/cards/batch', body: {
      'profile_id': profileId,
      'count': count,
      'batch': batch,
      'note': note,
      'code_len': codeLen,
    });
    return ((d['codes'] as List?) ?? []).map((e) => e.toString()).toList();
  }

  Future<Map<String, dynamic>> importCards({
    required String profileId,
    required List<String> codes,
    required String note,
  }) =>
      _send('POST', '/api/cards/import', body: {
        'profile_id': profileId,
        'codes': codes,
        'note': note,
      });

  Future<void> setCardDisabled(String code, bool disabled) =>
      _send('POST', '/api/cards/$code/${disabled ? 'disable' : 'enable'}');

  Future<void> deleteCard(String code) => _send('DELETE', '/api/cards/$code');

  Future<List<ActiveItem>> active() async {
    final d = await _send('GET', '/api/active');
    final list = (d['active'] as List?) ?? [];
    return list.map((e) => ActiveItem.fromJson((e as Map).cast<String, dynamic>())).toList();
  }

  Future<void> kick(String mac) => _send('POST', '/api/active/$mac/kick');

  Future<HotspotSettings> getSettings() async {
    final d = await _send('GET', '/api/settings');
    return HotspotSettings.fromJson(((d['settings'] ?? {}) as Map).cast<String, dynamic>());
  }

  Future<void> saveSettings(HotspotSettings s) =>
      _send('PUT', '/api/settings', body: s.toJson());

  Future<Map<String, dynamic>> backup() => _send('GET', '/api/backup');
}

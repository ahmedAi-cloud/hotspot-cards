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

  /// الدفعات اللي اتولدت قبل كده — عشان إعادة الطبع من قائمة
  Future<List<BatchInfo>> batches() async {
    final d = await _send('GET', '/api/batches');
    final list = (d['batches'] as List?) ?? [];
    return list.map((e) => BatchInfo.fromJson((e as Map).cast<String, dynamic>())).toList();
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
  }) async {
    final d = await _send('POST', '/api/cards/batch', body: {
      'profile_id': profileId,
      'count': count,
      'batch': batch,
      'note': note,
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

  /// كارت واحد + جلساته (شاشة تفاصيل الكارت)
  Future<Map<String, dynamic>> cardDetail(String code) =>
      _send('GET', '/api/cards/${Uri.encodeComponent(code)}');

  /// مسح كل الكروت اللي عدّت صلاحيتها. بيمسحهم واحد واحد بالـ DELETE الموجود،
  /// فمش محتاج أي حاجة جديدة على السيرفر.
  Future<({int deleted, int failed})> deleteExpired(
      {void Function(int done, int total)? onProgress}) async {
    var deleted = 0;
    var failed = 0;
    final total = await cardsTotal(status: 'expired');
    while (true) {
      final page = await cards(status: 'expired', limit: 200);
      if (page.isEmpty) break;
      var progressed = false;
      for (final c in page) {
        try {
          await deleteCard(c.code);
          deleted++;
          progressed = true;
        } catch (_) {
          failed++;
        }
        onProgress?.call(deleted, total);
      }
      // لو ولا كارت اتمسح في اللفة دي، نخرج بدل ما نلفّ على الفاضي
      if (!progressed) break;
    }
    return (deleted: deleted, failed: failed);
  }

  /// تجديد كارت: استهلاك صفر وصلاحية من دلوقتي
  Future<void> renewCard(String code, {String mac = ''}) => _send(
      'POST', '/api/cards/$code/renew${mac.isEmpty ? '' : '?mac=${Uri.encodeComponent(mac)}'}');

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

  Future<Map<String, dynamic>> restore(Map<String, dynamic> data) =>
      _send('POST', '/api/restore', body: data);

  Future<int> disableExpired() async {
    final d = await _send('POST', '/api/cards/disable-expired');
    return (d['disabled'] as num?)?.toInt() ?? 0;
  }

  Future<Map<String, dynamic>> system() => _send('GET', '/api/system');

  Future<Map<String, dynamic>> salesReport({String from = '', String to = ''}) =>
      _send('GET', '/api/report/sales', query: {'from': from, 'to': to});

  /// تقرير المبيعات CSV — بيرجع البايتات زي ما هي عشان تتحفظ ملف
  Future<List<int>> salesCsv({String from = '', String to = ''}) async {
    final uri = _uri('/api/report/sales', {'from': from, 'to': to, 'format': 'csv'});
    final res =
        await http.get(uri, headers: {'X-Token': token}).timeout(const Duration(seconds: 30));
    if (res.statusCode >= 400) {
      throw ApiException('التصدير فشل (${res.statusCode})');
    }
    return res.bodyBytes;
  }

  /// تصدير الكروت CSV (بنفس فلاتر التاب) — بيرجع البايتات زي ما هي عشان تتحفظ ملف
  Future<List<int>> cardsCsv({String q = '', String status = 'all', String batch = ''}) async {
    final uri = _uri('/api/cards.csv', {'q': q, 'status': status, 'batch': batch});
    final res =
        await http.get(uri, headers: {'X-Token': token}).timeout(const Duration(seconds: 60));
    if (res.statusCode >= 400) {
      throw ApiException('التصدير فشل (${res.statusCode})');
    }
    return res.bodyBytes;
  }

  // ---------- الملفات ----------

  Future<FileListing> listFiles(String path) async {
    final d = await _send('GET', '/api/files', query: {'path': path});
    final list = (d['entries'] as List?) ?? [];
    return FileListing(
      (d['path'] ?? path).toString(),
      (d['parent'] ?? '').toString(),
      list.map((e) => RemoteFile.fromJson((e as Map).cast<String, dynamic>())).toList(),
    );
  }

  Future<void> makeDir(String path) => _send('POST', '/api/files/mkdir', body: {'path': path});

  Future<void> deletePath(String path) => _send('POST', '/api/files/delete', body: {'path': path});

  Future<void> renamePath(String from, String to) =>
      _send('POST', '/api/files/rename', body: {'from': from, 'to': to});

  Future<List<int>> downloadFile(String path) async {
    final uri = _uri('/api/files/download', {'path': path});
    final res = await http
        .get(uri, headers: {'X-Token': token})
        .timeout(const Duration(seconds: 60));
    if (res.statusCode >= 400) {
      throw ApiException('التنزيل فشل (${res.statusCode})');
    }
    return res.bodyBytes;
  }

  Future<void> uploadFile(String dir, String name, List<int> bytes) async {
    final uri = _uri('/api/files/upload', {'path': dir});
    final req = http.MultipartRequest('POST', uri);
    req.headers['X-Token'] = token;
    req.files.add(http.MultipartFile.fromBytes('file', bytes, filename: name));
    final streamed = await req.send().timeout(const Duration(minutes: 5));
    final res = await http.Response.fromStream(streamed);
    Map<String, dynamic> data = {};
    try {
      data = (jsonDecode(utf8.decode(res.bodyBytes)) as Map).cast<String, dynamic>();
    } catch (_) {}
    if (res.statusCode >= 400 || data['ok'] == false) {
      throw ApiException((data['error'] ?? 'الرفع فشل (${res.statusCode})').toString());
    }
  }

  // ---------- الطرفية ----------

  Future<ExecResult> exec(String cmd, {int timeoutSec = 20}) async {
    final d = await _send('POST', '/api/exec', body: {'cmd': cmd, 'timeout_sec': timeoutSec});
    return ExecResult(
      (d['code'] as num?)?.toInt() ?? 0,
      (d['output'] ?? '').toString(),
      d['truncated'] == true,
      (d['note'] ?? '').toString(),
    );
  }

  // ---------- تصميم البوابة ----------

  Future<PortalDesign> portal() async {
    final d = await _send('GET', '/api/portal');
    final defs = ((d['defaults'] ?? {}) as Map).cast<String, dynamic>();
    return PortalDesign(
      (d['login'] ?? '').toString(),
      (d['status'] ?? '').toString(),
      (d['prices'] ?? '').toString(),
      (defs['login'] ?? '').toString(),
      (defs['status'] ?? '').toString(),
      (defs['prices'] ?? '').toString(),
      ((d['vars'] as List?) ?? []).map((e) => e.toString()).toList(),
      ((d['rowVars'] as List?) ?? []).map((e) => e.toString()).toList(),
    );
  }

  Future<void> savePortal({required String login, required String status, required String prices}) =>
      _send('PUT', '/api/portal', body: {'login': login, 'status': status, 'prices': prices});

  Future<void> resetPortal() => _send('POST', '/api/portal/reset');
}

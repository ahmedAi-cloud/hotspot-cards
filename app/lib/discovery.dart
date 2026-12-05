import 'dart:async';
import 'dart:convert';
import 'dart:io';

/// راوتر لقيناه على الشبكة المحلية.
///
/// زي Winbox: التطبيق بيلف على الشبكة اللي الجهاز متصل بيها، وكل جهاز بيرد على
/// `/health` بـ `{"ok":true,"version":"..."}` يبقى ده hotspotd.
class RouterHit {
  final String host;
  final int port;
  final String version;

  RouterHit({required this.host, required this.port, required this.version});

  /// العنوان اللي بيتكتب في خانة «عنوان الجهاز».
  String get base => 'http://$host:$port';

  /// بيفهم رد `/health` بتاع hotspotd. بيرجع null لو الرد مش من hotspotd.
  ///
  /// الرد المتوقع: `{"ok":true,"version":"1.0.22"}` — من غير توكن، فالبحث
  /// مايحتاجش كلمة السر.
  static RouterHit? fromHealth(String host, int port, String body) {
    try {
      final data = jsonDecode(body);
      if (data is! Map) return null;
      if (data['ok'] != true) return null;
      final v = (data['version'] ?? '').toString().trim();
      if (v.isEmpty) return null;
      return RouterHit(host: host, port: port, version: v);
    } catch (_) {
      return null;
    }
  }

  @override
  String toString() => '$base (نسخة $version)';
}

/// تقدّم البحث، بيتنادى مع كل جهاز اتفحص.
class DiscoveryProgress {
  final int done;
  final int total;
  final List<RouterHit> hits;
  const DiscoveryProgress(this.done, this.total, this.hits);

  double get fraction => total <= 0 ? 0 : done / total;
}

class RouterDiscovery {
  /// البورت اللي hotspotd بيسمع عليه افتراضيًا.
  static const int defaultPort = 8080;

  /// كل الأجهزة في نفس /24 بتاع العنوان (من غير عنوان الجهاز نفسه).
  ///
  /// دارت مابتدّيش عرض الشبكة (netmask)، وكل شبكات البيت تقريبًا /24، فده
  /// اللي بنلف عليه.
  static List<String> hostsInSlash24(String ip) {
    final parts = ip.trim().split('.');
    if (parts.length != 4) return const [];
    final a = int.tryParse(parts[0]);
    final b = int.tryParse(parts[1]);
    final c = int.tryParse(parts[2]);
    if (a == null || b == null || c == null) return const [];
    if (a < 0 || a > 255 || b < 0 || b > 255 || c < 0 || c > 255) return const [];
    final out = <String>[];
    for (var i = 1; i <= 254; i++) {
      final host = '$a.$b.$c.$i';
      if (host == ip.trim()) continue;
      out.add(host);
    }
    return out;
  }

  /// عناوين IPv4 بتاعة الجهاز ده (من غير loopback ولينك-لوكل).
  static Future<List<String>> localAddresses() async {
    try {
      final list = await NetworkInterface.list(
        type: InternetAddressType.IPv4,
        includeLoopback: false,
      );
      final out = <String>[];
      for (final ni in list) {
        for (final a in ni.addresses) {
          if (a.isLoopback) continue;
          final s = a.address;
          if (s.startsWith('169.254.')) continue; // لينك-لوكل: مفيش راوتر عليها
          if (!out.contains(s)) out.add(s);
        }
      }
      return out;
    } catch (_) {
      return const [];
    }
  }

  /// بيلف على كل الأجهزة في شبكات الجهاز ويرجّع اللي بيرد hotspotd.
  ///
  /// [hosts] للتجربة بس: لو اتبعتت، بيلف على الأجهزة دي بدل شبكات الجهاز.
  static Future<List<RouterHit>> scan({
    int? port,
    void Function(DiscoveryProgress)? onProgress,
    Duration perHost = const Duration(milliseconds: 700),
    int parallel = 64,
    List<String>? hosts,
  }) async {
    final p = port ?? defaultPort;
    final targets = <String>[];
    if (hosts != null) {
      targets.addAll(hosts);
    } else {
      final addrs = await localAddresses();
      for (final a in addrs) {
        for (final h in hostsInSlash24(a)) {
          if (!targets.contains(h)) targets.add(h);
        }
      }
    }
    final hits = <RouterHit>[];
    if (targets.isEmpty) {
      onProgress?.call(DiscoveryProgress(0, 0, hits));
      return hits;
    }

    final client = HttpClient()..connectionTimeout = const Duration(milliseconds: 250);
    var done = 0;
    var next = 0;
    final total = targets.length;

    Future<void> worker() async {
      while (true) {
        if (next >= total) return;
        final host = targets[next];
        next++;
        final hit = await _probe(client, host, p, perHost);
        done++;
        if (hit != null && !hits.any((h) => h.base == hit.base)) hits.add(hit);
        onProgress?.call(DiscoveryProgress(done, total, List<RouterHit>.unmodifiable(hits)));
      }
    }

    try {
      final n = parallel < total ? parallel : total;
      await Future.wait(List<Future<void>>.generate(n, (_) => worker()));
    } finally {
      client.close(force: true);
    }
    hits.sort((a, b) => a.host.compareTo(b.host));
    return hits;
  }

  static Future<RouterHit?> _probe(HttpClient client, String host, int port, Duration perHost) async {
    try {
      final req = await client.getUrl(Uri.parse('http://$host:$port/health')).timeout(perHost);
      req.headers.set(HttpHeaders.connectionHeader, 'close');
      final res = await req.close().timeout(perHost);
      if (res.statusCode != 200) return null;
      final body = await res.transform(utf8.decoder).join().timeout(perHost);
      return RouterHit.fromHealth(host, port, body);
    } catch (_) {
      return null;
    }
  }

  /// بورت من نص عنوان زي `http://192.168.1.5:8080` أو `192.168.1.5`.
  static int portFromAddress(String text) {
    final t = text.trim();
    if (t.isEmpty) return defaultPort;
    var s = t;
    if (!s.contains('://')) s = 'http://$s';
    try {
      final u = Uri.parse(s);
      if (u.hasPort && u.port > 0) return u.port;
    } catch (_) {}
    return defaultPort;
  }
}

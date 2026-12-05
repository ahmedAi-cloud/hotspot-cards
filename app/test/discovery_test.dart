import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import 'package:hotspot_manager/discovery.dart';

void main() {
  test('hostsInSlash24 covers the subnet but skips our own address', () {
    final hosts = RouterDiscovery.hostsInSlash24('192.168.1.20');
    expect(hosts.length, 253);
    expect(hosts.contains('192.168.1.20'), isFalse);
    expect(hosts.contains('192.168.1.1'), isTrue);
    expect(hosts.contains('192.168.1.5'), isTrue);
    expect(hosts.contains('192.168.1.254'), isTrue);
    expect(hosts.contains('192.168.1.0'), isFalse);
    expect(hosts.contains('192.168.1.255'), isFalse);
  });

  test('hostsInSlash24 handles a bad address', () {
    expect(RouterDiscovery.hostsInSlash24(''), isEmpty);
    expect(RouterDiscovery.hostsInSlash24('192.168.1'), isEmpty);
    expect(RouterDiscovery.hostsInSlash24('a.b.c.d'), isEmpty);
  });

  test('fromHealth reads a hotspotd reply', () {
    final hit = RouterHit.fromHealth('192.168.1.5', 8080, '{"ok":true,"version":"1.0.22"}');
    expect(hit, isNotNull);
    expect(hit!.base, 'http://192.168.1.5:8080');
    expect(hit.version, '1.0.22');
  });

  test('fromHealth rejects anything that is not hotspotd', () {
    expect(RouterHit.fromHealth('10.0.0.1', 8080, '<html>openNDS</html>'), isNull);
    expect(RouterHit.fromHealth('10.0.0.1', 8080, '{"ok":false,"error":"كلمة السر غلط"}'), isNull);
    expect(RouterHit.fromHealth('10.0.0.1', 8080, '{"ok":true}'), isNull);
    expect(RouterHit.fromHealth('10.0.0.1', 8080, ''), isNull);
  });

  _scanTests();

  test('portFromAddress keeps the typed port, else 8080', () {
    expect(RouterDiscovery.portFromAddress('http://192.168.1.5:8080'), 8080);
    expect(RouterDiscovery.portFromAddress('192.168.1.5:9000'), 9000);
    expect(RouterDiscovery.portFromAddress('192.168.1.5'), 8080);
    expect(RouterDiscovery.portFromAddress(''), 8080);
    expect(RouterDiscovery.portFromAddress('http://router.lan'), 8080);
  });
}

// بحث حقيقي على شبكة محلية: سيرفر صغير بيرد زي hotspotd.
void _scanTests() {
  test('scan finds a host that answers /health like hotspotd', () async {
    HttpOverrides.global = null;
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((req) {
      final res = req.response;
      if (req.uri.path == '/health') {
        res.statusCode = 200;
        res.headers.contentType = ContentType.json;
        res.write('{"ok":true,"version":"1.0.22"}');
      } else {
        res.statusCode = 404;
      }
      res.close();
    });
    try {
      final hits = await RouterDiscovery.scan(hosts: ['127.0.0.1'], port: server.port);
      expect(hits.length, 1);
      expect(hits.first.base, 'http://127.0.0.1:${server.port}');
      expect(hits.first.version, '1.0.22');
    } finally {
      await server.close(force: true);
    }
  });

  test('scan skips a host that is not hotspotd', () async {
    HttpOverrides.global = null;
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((req) {
      req.response
        ..statusCode = 200
        ..headers.contentType = ContentType.html
        ..write('<html>openNDS portal</html>');
      req.response.close();
    });
    try {
      final hits = await RouterDiscovery.scan(hosts: ['127.0.0.1'], port: server.port);
      expect(hits, isEmpty);
    } finally {
      await server.close(force: true);
    }
  });
}

// رندر شاشات الموبايل 360×800 لمراجعتها بالعين قبل النشر.
//
//   flutter test tool/renders/phone_layout_test.dart --update-goldens
//
// الصور بتطلع في tool/renders/goldens/phone-*.png
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:hotspot_manager/main.dart';

const _stats = {
  'total': 45,
  'new': 12,
  'active': 20,
  'used': 9,
  'expired': 2,
  'disabled': 2,
  'online': 3,
};

const _profile = {
  'id': 'p1',
  'name': '1 جيجا / 3 أيام',
  'down_kbps': 4096,
  'up_kbps': 3072,
  'session_min': 0,
  'uptime_min': 4320,
  'data_mb': 1024,
  'validity_days': 3,
  'shared_users': 1,
  'price': 15,
};

Map<String, dynamic> _card(String code, String status, String statusAr, int usedBytes,
        String remain) =>
    {
      'code': code,
      'profile_id': 'p1',
      'profile_name': '1 جيجا / 3 أيام',
      'batch': '4 ديسمبر — محل النور',
      'note': '',
      'status': status,
      'first_used': 1765000000,
      'used_sec': 3600,
      'used_bytes': usedBytes,
      'remain_sec': 0,
      'remain_bytes': 1024 * 1024 * 700,
      'expires_at': 0,
    };

http.Response _json(Object body) =>
    http.Response.bytes(utf8.encode(jsonEncode(body)), 200,
        headers: {'content-type': 'application/json; charset=utf-8'});

MockClient _client() => MockClient((req) async {
      final p = req.url.path;
      // كارت واحد + جلساته (شاشة تفاصيل الكارت)
      if (req.method == 'GET' && p.startsWith('/api/cards/')) {
        final code = p.split('/').last;
        return _json({
          'ok': true,
          'card': _card(code, 'active', 'نشط', 180 * 1024 * 1024, 'باقي 2 أيام'),
          'sessions': [
            {
              'id': 's2',
              'code': code,
              'mac': 'AA:BB:CC:44:55:66',
              'ip': '192.168.50.102',
              'start': 1765001800,
              'last_seen': 1765005400,
              'last_sec': 3600,
              'last_bytes': 180 * 1024 * 1024,
              'active': true,
              'ended': 0,
            },
            {
              'id': 's1',
              'code': code,
              'mac': 'AA:BB:CC:11:22:33',
              'ip': '192.168.50.101',
              'start': 1764900000,
              'last_seen': 1764910000,
              'last_sec': 2400,
              'last_bytes': 64 * 1024 * 1024,
              'active': false,
              'ended': 1764910000,
            },
          ],
        });
      }
      switch (p) {
        case '/api/ping':
          return _json({
            'ok': true,
            'version': '1.0.32',
            'nds_ok': true,
            'stats': _stats,
            'settings': {'net_name': 'شبكة النور', 'phone': '01000000000'},
          });
        case '/api/stats':
          return _json({'ok': true, 'stats': _stats, ..._stats});
        case '/api/active':
          return _json({
            'ok': true,
            'active': [
              {
                'id': 'a1',
                'code': '48392017',
                'mac': 'AA:BB:CC:11:22:33',
                'ip': '192.168.50.101',
                'start': 1765000000,
                'last_seen': 1765001800,
                'limit_sec': 0,
                'profile_name': '1 جيجا / 3 أيام',
                'card_used_bytes': 180 * 1024 * 1024,
                'card_remain_bytes': 844 * 1024 * 1024,
                'card_remain_sec': 0,
                'card_expires_at': 0,
              },
              {
                'id': 'a2',
                'code': '77120394',
                'mac': 'AA:BB:CC:44:55:66',
                'ip': '192.168.50.102',
                'start': 1765000000,
                'last_seen': 1765001000,
                'limit_sec': 0,
                'profile_name': '2 جيجا / 5 أيام',
                'card_used_bytes': 640 * 1024 * 1024,
                'card_remain_bytes': 1408 * 1024 * 1024,
                'card_remain_sec': 0,
                'card_expires_at': 0,
              },
            ],
          });
        case '/api/cards':
          final q = (req.url.queryParameters['q'] ?? '').trim();
          final all = [
            _card('48392017', 'new', 'جديد', 0, 'باقي 3 أيام'),
            _card('77120394', 'active', 'نشط', 180 * 1024 * 1024, 'باقي 2 أيام'),
            _card('10558220', 'used', 'خلص', 1024 * 1024 * 1024, 'خلص'),
            _card('90211476', 'disabled', 'معطل', 0, 'باقي 3 أيام'),
            _card('30509132', 'new', 'جديد', 0, 'باقي 3 أيام'),
          ];
          final list = q.isEmpty
              ? all
              : all.where((c) => (c['code'] as String).contains(q)).toList();
          return _json({'ok': true, 'total': q.isEmpty ? 45 : list.length, 'cards': list});
        case '/api/cards/total':
          final q = (req.url.queryParameters['q'] ?? '').trim();
          return _json({'ok': true, 'total': q.isEmpty ? 45 : 1});
        case '/api/profiles':
          return _json({
            'ok': true,
            'profiles': [
              {'profile': _profile, 'cards': 18},
              {
                'profile': {..._profile, 'id': 'p2', 'name': '2 جيجا / 5 أيام', 'data_mb': 2048, 'price': 25},
                'cards': 14,
              },
              {
                'profile': {..._profile, 'id': 'p3', 'name': '10 جيجا / 10 أيام', 'data_mb': 10240, 'price': 60},
                'cards': 13,
              },
            ],
          });
        case '/api/batches':
          return _json({
            'ok': true,
            'batches': [
              {'name': '4 ديسمبر — محل النور', 'count': 40},
              {'name': '3 ديسمبر', 'count': 25},
            ],
          });
        case '/api/settings':
          return _json({
            'ok': true,
            'settings': {
              'net_name': 'شبكة النور',
              'phone': '01000000000',
              'note': 'الكارت بيبدأ من أول دخول',
              'card_template': 3,
              'exec_disabled': false,
            },
            'net_name': 'شبكة النور',
            'phone': '01000000000',
            'note': 'الكارت بيبدأ من أول دخول',
            'card_template': 3,
            'exec_disabled': false,
          });
        case '/api/system':
          return _json({'ok': true, 'version': '1.0.32', 'uptime': 3600});
        default:
          return _json({'ok': true});
      }
    });

Future<void> _loadFonts() async {
  // في الاختبارات مفيش خطوط حقيقية، فبنحمّل خط التطبيق + Roboto للاتيني والعلامات
  final arabic =
      await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf');
  final latin = ByteData.sublistView(File(
          '/tmp/flutter/bin/cache/artifacts/material_fonts/Roboto-Regular.ttf')
      .readAsBytesSync());
  await (FontLoader('NotoSansArabic')..addFont(Future.value(arabic))).load();
  for (final family in ['Roboto', 'Consolas', 'monospace']) {
    await (FontLoader(family)..addFont(Future.value(latin))).load();
  }
  // أيقونات Material عشان الرندر يبان زي التطبيق بالظبط
  final iconBytes = ByteData.sublistView(File(
          '/tmp/flutter/bin/cache/artifacts/material_fonts/MaterialIcons-Regular.otf')
      .readAsBytesSync());
  await (FontLoader('MaterialIcons')..addFont(Future.value(iconBytes))).load();
}

Widget _app() {
  final theme = ThemeData(
    useMaterial3: true,
    fontFamily: 'NotoSansArabic',
    fontFamilyFallback: const ['Roboto'],
    colorScheme: ColorScheme.fromSeed(seedColor: kBlue),
    scaffoldBackgroundColor: kBg,
    visualDensity: VisualDensity.compact,
    dialogTheme: const DialogThemeData(
      insetPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 24),
    ),
  );
  return MaterialApp(
    debugShowCheckedModeBanner: false,
    theme: theme,
    builder: (context, child) =>
        Directionality(textDirection: TextDirection.rtl, child: child ?? const SizedBox()),
    home: Shell(
      config: AppConfig(base: '192.168.50.1:8080', token: 'test'),
      onChangeConfig: (_) async {},
    ),
  );
}

void main() {
  setUpAll(_loadFonts);

  testWidgets('رندر شاشات الموبايل', (tester) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);

    await http.runWithClient(() async {
      await tester.pumpWidget(_app());
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));

      await expectLater(
          find.byType(MaterialApp), matchesGoldenFile('goldens/phone-1-active.png'));

      Future<void> openDrawer() async {
        await tester.tap(find.byIcon(Icons.menu));
        await tester.pumpAndSettle(const Duration(milliseconds: 100));
      }

      Future<void> tab(String name, String file) async {
        await openDrawer();
        await tester.tap(find.widgetWithText(ListTile, name));
        await tester.pump(const Duration(milliseconds: 300));
        await tester.pumpAndSettle(const Duration(milliseconds: 100));
        await expectLater(find.byType(MaterialApp), matchesGoldenFile('goldens/$file'));
      }

      await tab('الكروت', 'phone-2-cards.png');

      // شاشة الكارت: ضغطة على صف
      await tester.tap(find.text('48392017').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/phone-18-card-sheet.png'));
      await tester.tap(find.text('إغلاق').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await tab('البروفايلات', 'phone-3-profiles.png');
      await tab('توليد كروت', 'phone-4-vouchers.png');

      // نافذة استيراد الكروت القديمة
      await tab('الكروت', 'phone-5-cards-again.png');
      await tester.tap(find.text('استيراد').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(
          find.byType(MaterialApp), matchesGoldenFile('goldens/phone-6-import.png'));
      await tester.tap(find.text('إلغاء').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));

      // البحث بيفلتر القايمة: السطر لازم يقول «1 من 45» مش يبان كأن الكروت راحت
      await tab('الكروت', 'phone-5b-cards-all.png');
      await tester.enterText(find.byType(TextField).first, '30509132');
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/phone-19-cards-filtered.png'));
      await tester.tap(find.text('امسح البحث').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));

      await tab('الإعدادات', 'phone-7-settings.png');

      // القايمة الجانبية مفتوحة، وبعد ما نختار تاب منها
      await openDrawer();
      await expectLater(
          find.byType(MaterialApp), matchesGoldenFile('goldens/phone-14-drawer.png'));
      await tester.tap(find.widgetWithText(ListTile, 'التقارير'));
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/phone-15-drawer-picked.png'));

      // باقي التابات
      await tab('تصميم البوابة', 'phone-8-portal.png');
      await tab('التقارير', 'phone-9-reports.png');
      await tab('الملفات', 'phone-10-files.png');
      await tab('الطرفية', 'phone-11-terminal.png');

      // نفس العرض 360 بس أطول، عشان يبان باقي الصفحة (آخر دفعة / إعدادات العميل)
      tester.view.physicalSize = const Size(360, 1400);
      await tab('توليد كروت', 'phone-12-vouchers-full.png');
      await tab('الإعدادات', 'phone-13-settings-full.png');

      // موبايل بنوتش وشريط حالة (44 فوق / 34 تحت): الـ AppBar مش تحتهم
      tester.view.physicalSize = const Size(360, 800);
      tester.view.padding = const FakeViewPadding(top: 44, bottom: 34);
      await tab('الكروت', 'phone-16-notch.png');
      await openDrawer();
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/phone-17-notch-drawer.png'));
    }, () => _client());
  });

  // الويندوز لازم يفضل زي ما هو — الرندر ده بيتأكد إن شريط الأزرار مش بيعوم
  testWidgets('رندر شاشات الويندوز', (tester) async {
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);
    tester.view.physicalSize = const Size(1280, 800);

    await http.runWithClient(() async {
      await tester.pumpWidget(_app());
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));

      await tester.tap(find.text('الكروت').first);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/desk-1-cards-1280.png'));

      tester.view.physicalSize = const Size(1024, 700);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      await expectLater(find.byType(MaterialApp),
          matchesGoldenFile('goldens/desk-2-cards-1024.png'));
    }, () => _client());
  });
}

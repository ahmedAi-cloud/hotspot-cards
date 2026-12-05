import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show rootBundle;
import 'package:flutter_test/flutter_test.dart';
import 'package:pdf/widgets.dart' as pw;

import 'package:hotspot_manager/main.dart';
import 'package:hotspot_manager/models.dart';
import 'package:hotspot_manager/sheet.dart';

void main() {
  test('helpers format bytes and duration', () {
    expect(humanBytes(1024 * 1024 * 1024), '1.00 جيجا');
    expect(humanBytes(512 * 1024 * 1024), '512 ميجا');
    expect(humanBytes(-1), 'بدون حد');
    expect(humanDuration(3600), '1:00 ساعة');
    expect(humanDuration(90), '1 دقيقة');
    expect(humanDuration(-1), 'بدون حد');
    expect(kbpsToMbps(10240), '10');
    expect(kbpsToMbps(2048), '2');
  });

  test('card json maps fields and arabic status', () {
    final c = CardItem.fromJson({
      'code': 'AB12-CD34',
      'profile_id': 'p1',
      'profile_name': '2 جيجا',
      'batch': 'دفعة 1',
      'note': '',
      'status': 'active',
      'first_used': 100,
      'used_sec': 60,
      'used_bytes': 2048,
      'remain_sec': 3600,
      'remain_bytes': 1024,
      'expires_at': 0,
    });
    expect(c.code, 'AB12-CD34');
    expect(c.statusAr, 'نشط');
    expect(c.usedBytes, 2048);
  });

  test('profile speed label and json round trip', () {
    const p = Profile(id: 'p', name: 'x', downKbps: 10240, upKbps: 2048, dataMb: 2048);
    expect(p.speedLabel, '10 / 2');
    final back = Profile.fromJson(p.toJson());
    expect(back.downKbps, 10240);
    expect(back.dataMb, 2048);
  });

  test('pdf sheet has 40 slots and real pdf header', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final font = pw.Font.ttf(await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf'));
    final codes = List.generate(
        40, (i) => 'AB${i.toString().padLeft(2, '0')}-CD${i.toString().padLeft(2, '0')}');
    for (final t in [1, 2, 3]) {
      final bytes = await buildCardsPdf(
          codes: codes, arabic: font, sizeLabel: '2 جيجا', priceLabel: '30 جنيه', template: t);
      expect(bytes.length, greaterThan(1000));
      expect(String.fromCharCodes(bytes.sublist(0, 4)), '%PDF');
    }
    final noPrice = await buildCardsPdf(
        codes: codes, arabic: font, sizeLabel: '2 جيجا', priceLabel: '', template: 3);
    expect(noPrice.length, greaterThan(1000));
  });

  test('pdf sheet draws a QR per card when a portal host is given', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final font = pw.Font.ttf(await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf'));
    final codes = List.generate(40, (i) => '123456${i.toString().padLeft(2, '0')}');
    for (final t in [1, 2, 3]) {
      final plain = await buildCardsPdf(
          codes: codes, arabic: font, sizeLabel: '2 جيجا', priceLabel: '30 جنيه', template: t);
      final withQr = await buildCardsPdf(
          codes: codes,
          arabic: font,
          sizeLabel: '2 جيجا',
          priceLabel: '30 جنيه',
          template: t,
          portalHost: '192.168.1.1');
      expect(String.fromCharCodes(withQr.sublist(0, 4)), '%PDF');
      expect(withQr.length, greaterThan(plain.length));
      // مفيش عنوان = مفيش QR حتى لو الطلب شغال
      final noHost = await buildCardsPdf(
          codes: codes, arabic: font, template: t, portalHost: '', showQr: true);
      expect(noHost.length, lessThan(withQr.length));
    }
  });

  test('settings keep the chosen card template', () {
    const s = HotspotSettings(netName: 'ن', phone: '1', note: 'x', cardTemplate: 2);
    expect(HotspotSettings.fromJson(s.toJson()).cardTemplate, 2);
    expect(const HotspotSettings().cardTemplate, 3);
    expect(HotspotSettings.fromJson({'card_template': 9}).cardTemplate, 3);
  });

  test('settings round-trip exec_disabled (was always reset to false)', () {
    const locked = HotspotSettings(execDisabled: true);
    expect(HotspotSettings.fromJson(locked.toJson()).execDisabled, true);
    const unlocked = HotspotSettings();
    expect(HotspotSettings.fromJson(unlocked.toJson()).execDisabled, false);
    expect(HotspotSettings.fromJson({}).execDisabled, false);
  });

  test('mbps and days conversions', () {
    expect(mbpsToKbps('10'), 10240);
    expect(mbpsToKbps('2.5'), 2560);
    expect(kbpsToMbpsText(10240), '10');
    expect(kbpsToMbpsText(2560), '2.5');
    expect(daysToMin('1'), 1440);
    expect(daysToMin('2.5'), 3600);
    expect(minToDaysText(1440), '1');
    expect(minToDaysText(2160), '1.5');
  });

  test('remote file json', () {
    final f = RemoteFile.fromJson({
      'name': 'a.txt',
      'path': '/root/a.txt',
      'dir': false,
      'size': 2048,
      'mtime': 100,
      'mode': '-rw-r--r--',
    });
    expect(f.name, 'a.txt');
    expect(f.dir, false);
    expect(f.sizeLabel, '2 كيلو');
    final d = RemoteFile.fromJson({'name': 'etc', 'path': '/etc', 'dir': true});
    expect(d.dir, true);
    expect(d.sizeLabel, '');
  });

  testWidgets('setup screen asks for device address and token', (tester) async {
    await tester.pumpWidget(MaterialApp(
      home: SetupScreen(
        config: AppConfig(),
        onSaved: (_) {},
      ),
    ));
    expect(find.text('مدير كروت الواي فاي'), findsOneWidget);
    expect(find.text('اتصال'), findsOneWidget);
    expect(find.byType(TextField), findsNWidgets(2));
  });
}

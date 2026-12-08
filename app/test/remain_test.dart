import 'package:flutter_test/flutter_test.dart';
import 'package:hotspot_manager/models.dart';

void main() {
  test('باقي الأيام بيغلب البيانات والوقت لو الكارت ليه صلاحية', () {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    expect(remainLabelFor(expiresAt: now + 3 * 86400, remainBytes: -1, remainSec: -1),
        'باقي 3 أيام');
    expect(remainLabelFor(expiresAt: now + 86400, remainBytes: -1, remainSec: -1), 'باقي يوم');
    expect(remainLabelFor(expiresAt: now + 2 * 86400, remainBytes: -1, remainSec: -1),
        'باقي يومين');
    expect(remainLabelFor(expiresAt: now - 60, remainBytes: -1, remainSec: -1), 'خلصت المدة');
  });

  test('من غير صلاحية: البيانات، وبعدها الوقت، وبعدها بدون حد', () {
    expect(remainLabelFor(expiresAt: 0, remainBytes: 512 * 1024 * 1024, remainSec: -1), '512 ميجا');
    expect(remainLabelFor(expiresAt: 0, remainBytes: -1, remainSec: 3600), '1:00 ساعة');
    expect(remainLabelFor(expiresAt: 0, remainBytes: -1, remainSec: -1), 'بدون حد');
  });

  test('صف المتصلين بيقرا بيانات الكارت من رد السيرفر', () {
    final it = ActiveItem.fromJson({
      'code': '12345678',
      'card_used_bytes': 100,
      'card_remain_bytes': 300 * 1024,
      'card_remain_sec': -1,
      'card_expires_at': 0,
    });
    expect(it.cardUsedBytes, 100);
    expect(it.remainLabel, '300 كيلو');
  });

  test('الدفعة من غير اسم بتتعرض باسم واضح', () {
    expect(const BatchInfo(batch: '  ').label, 'بدون اسم دفعة');
    expect(const BatchInfo(batch: 'دفعة أ', count: 3).label, 'دفعة أ');
  });
}

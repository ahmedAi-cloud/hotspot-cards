import 'package:flutter_test/flutter_test.dart';
import 'package:hotspot_manager/models.dart';

void main() {
  test('تقسيم الأكواد الملصوقة: سطور وفواصل ومسافات', () {
    expect(parseCodeList('12345678\n87654321'), ['12345678', '87654321']);
    expect(parseCodeList('12345678, 87654321;11112222'), ['12345678', '87654321', '11112222']);
    expect(parseCodeList('  12345678   \r\n\r\n87654321  '), ['12345678', '87654321']);
    expect(parseCodeList(''), isEmpty);
    expect(parseCodeList(' , ; \n '), isEmpty);
  });

  test('الكارت المستورد بياخد اسم الباقة والصلاحية من أول دخول', () {
    final c = CardItem.fromJson({
      'code': '12345678',
      'profile_id': 'p1',
      'profile_name': 'يومي',
      'batch': 'مستورد',
      'status': 'new',
      'first_used': 0,
      'expires_at': 0,
      'remain_bytes': 2 * 1024 * 1024 * 1024,
      'remain_sec': -1,
    });
    expect(c.statusAr, 'جديد');
    expect(c.batch, 'مستورد');
    expect(c.remainLabel, '2.00 جيجا');
  });
}

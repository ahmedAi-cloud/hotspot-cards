import 'dart:io';

import 'package:path_provider/path_provider.dart';

/// المجلد اللي بنحفظ فيه الإعدادات والملفات المصدّرة (CSV / PDF / نسخة احتياطية).
///
/// ويندوز: جنب الملف التنفيذي زي الأول — مفيش أي تغيير في السلوك هناك.
/// أندرويد / iOS: مجلد مستندات التطبيق، لأن مجلد التنفيذ هناك مش قابل للكتابة.
class AppPaths {
  static String? _dir;

  static Future<void> init() async {
    if (_dir != null) return;
    if (Platform.isAndroid || Platform.isIOS) {
      try {
        _dir = (await getApplicationDocumentsDirectory()).path;
        return;
      } catch (_) {}
    }
    try {
      _dir = File(Platform.resolvedExecutable).parent.path;
    } catch (_) {
      _dir = Directory.systemTemp.path;
    }
  }

  /// متاح بعد init()؛ قبل كده بيرجع مجلد مؤقت بدل ما يرمي
  static String get dir => _dir ?? Directory.systemTemp.path;
}

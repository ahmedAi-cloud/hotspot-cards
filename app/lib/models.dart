class Profile {
  final String id;
  final String name;
  final int downKbps;
  final int upKbps;
  final int sessionMin;
  final int uptimeMin;
  final int dataMb;
  final int validityDays;
  final int sharedUsers;
  final double price;

  const Profile({
    this.id = '',
    this.name = '',
    this.downKbps = 0,
    this.upKbps = 0,
    this.sessionMin = 0,
    this.uptimeMin = 0,
    this.dataMb = 0,
    this.validityDays = 0,
    this.sharedUsers = 1,
    this.price = 0,
  });

  factory Profile.fromJson(Map<String, dynamic> j) => Profile(
        id: (j['id'] ?? '').toString(),
        name: (j['name'] ?? '').toString(),
        downKbps: _i(j['down_kbps']),
        upKbps: _i(j['up_kbps']),
        sessionMin: _i(j['session_min']),
        uptimeMin: _i(j['uptime_min']),
        dataMb: _i(j['data_mb']),
        validityDays: _i(j['validity_days']),
        sharedUsers: _i(j['shared_users']),
        price: _d(j['price']),
      );

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'down_kbps': downKbps,
        'up_kbps': upKbps,
        'session_min': sessionMin,
        'uptime_min': uptimeMin,
        'data_mb': dataMb,
        'validity_days': validityDays,
        'shared_users': sharedUsers,
        'price': price,
      };

  Profile copyWith({
    String? id,
    String? name,
    int? downKbps,
    int? upKbps,
    int? sessionMin,
    int? uptimeMin,
    int? dataMb,
    int? validityDays,
    int? sharedUsers,
    double? price,
  }) =>
      Profile(
        id: id ?? this.id,
        name: name ?? this.name,
        downKbps: downKbps ?? this.downKbps,
        upKbps: upKbps ?? this.upKbps,
        sessionMin: sessionMin ?? this.sessionMin,
        uptimeMin: uptimeMin ?? this.uptimeMin,
        dataMb: dataMb ?? this.dataMb,
        validityDays: validityDays ?? this.validityDays,
        sharedUsers: sharedUsers ?? this.sharedUsers,
        price: price ?? this.price,
      );

  String get speedLabel {
    if (downKbps <= 0) return 'بدون حد';
    return '${kbpsToMbps(downKbps)} / ${kbpsToMbps(upKbps)}';
  }
}

class ProfileEntry {
  final Profile profile;
  final int cards;
  ProfileEntry(this.profile, this.cards);
}

/// دفعة كروت اتولدت قبل كده — لإعادة الطبع من قائمة بدل كتابة الاسم.
class BatchInfo {
  final String batch;
  final int count;
  final int newCount;
  final int usedCount;
  final String profileName;
  final int createdAt;

  const BatchInfo({
    this.batch = '',
    this.count = 0,
    this.newCount = 0,
    this.usedCount = 0,
    this.profileName = '',
    this.createdAt = 0,
  });

  factory BatchInfo.fromJson(Map<String, dynamic> j) => BatchInfo(
        batch: (j['batch'] ?? '').toString(),
        count: _i(j['count']),
        newCount: _i(j['new_count']),
        usedCount: _i(j['used_count']),
        profileName: (j['profile_name'] ?? '').toString(),
        createdAt: _i(j['created_at']),
      );

  String get label => batch.trim().isEmpty ? 'بدون اسم دفعة' : batch;
}

class CardItem {
  final String code;
  final String profileId;
  final String profileName;
  final String batch;
  final String note;
  final String status;
  final int firstUsed;
  final int usedSec;
  final int usedBytes;
  final int remainSec;
  final int remainBytes;
  final int expiresAt;

  CardItem({
    required this.code,
    required this.profileId,
    required this.profileName,
    required this.batch,
    required this.note,
    required this.status,
    required this.firstUsed,
    required this.usedSec,
    required this.usedBytes,
    required this.remainSec,
    required this.remainBytes,
    required this.expiresAt,
  });

  factory CardItem.fromJson(Map<String, dynamic> j) => CardItem(
        code: (j['code'] ?? '').toString(),
        profileId: (j['profile_id'] ?? '').toString(),
        profileName: (j['profile_name'] ?? '').toString(),
        batch: (j['batch'] ?? '').toString(),
        note: (j['note'] ?? '').toString(),
        status: (j['status'] ?? 'new').toString(),
        firstUsed: _i(j['first_used']),
        usedSec: _i(j['used_sec']),
        usedBytes: _i(j['used_bytes']),
        remainSec: _i(j['remain_sec']),
        remainBytes: _i(j['remain_bytes']),
        expiresAt: _i(j['expires_at']),
      );

  /// المتبقي بشكل مقروء: الأيام لو الكارت ليه صلاحية، وبعدها البيانات أو الوقت.
  String get remainLabel =>
      remainLabelFor(expiresAt: expiresAt, remainBytes: remainBytes, remainSec: remainSec);

  String get statusAr {
    switch (status) {
      case 'new':
        return 'جديد';
      case 'active':
        return 'نشط';
      case 'used':
        return 'خلص';
      case 'expired':
        return 'منتهي';
      case 'disabled':
        return 'معطل';
      default:
        return status;
    }
  }
}

class ActiveItem {
  final String id;
  final String code;
  final String mac;
  final String ip;
  final int start;
  final int lastSeen;
  final int limitSec;
  final String profileName;
  // بيانات الكارت نفسه (مش الجلسة) — السيرفر بيبعتها مع كل صف
  final int cardUsedBytes;
  final int cardRemainBytes;
  final int cardRemainSec;
  final int cardExpiresAt;
  // السرعة اللحظية (بايت/ثانية) — السيرفر بيحسبها من عدّادات openNDS كل ثانية
  final int downBps;
  final int upBps;

  ActiveItem({
    required this.id,
    required this.code,
    required this.mac,
    required this.ip,
    required this.start,
    required this.lastSeen,
    required this.limitSec,
    required this.profileName,
    this.cardUsedBytes = 0,
    this.cardRemainBytes = -1,
    this.cardRemainSec = -1,
    this.cardExpiresAt = 0,
    this.downBps = 0,
    this.upBps = 0,
  });

  factory ActiveItem.fromJson(Map<String, dynamic> j) => ActiveItem(
        id: (j['id'] ?? '').toString(),
        code: (j['code'] ?? '').toString(),
        mac: (j['mac'] ?? '').toString(),
        ip: (j['ip'] ?? '').toString(),
        start: _i(j['start']),
        lastSeen: _i(j['last_seen']),
        limitSec: _i(j['limit_sec']),
        profileName: (j['profile_name'] ?? '').toString(),
        cardUsedBytes: _i(j['card_used_bytes']),
        cardRemainBytes: j['card_remain_bytes'] == null ? -1 : _i(j['card_remain_bytes']),
        cardRemainSec: j['card_remain_sec'] == null ? -1 : _i(j['card_remain_sec']),
        cardExpiresAt: _i(j['card_expires_at']),
        downBps: _i(j['down_bps']),
        upBps: _i(j['up_bps']),
      );

  /// المتبقي للعميل: الأيام لو الكارت ليه صلاحية، وإلا الجيجات أو الوقت.
  String get remainLabel => remainLabelFor(
        expiresAt: cardExpiresAt,
        remainBytes: cardRemainBytes,
        remainSec: cardRemainSec,
      );
}

/// المتبقي بشكل مقروء: الأيام لو الكارت ليه صلاحية، وبعدها البيانات، وبعدها الوقت.
/// expiresAt / remainBytes / remainSec بتيجي من السيرفر (-1 = بدون حد، 0 = مش محدد).
String remainLabelFor({required int expiresAt, required int remainBytes, required int remainSec}) {
  if (expiresAt > 0) {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final left = expiresAt - now;
    if (left <= 0) return 'خلصت المدة';
    final days = (left / 86400).ceil();
    if (days == 1) return 'باقي يوم';
    if (days == 2) return 'باقي يومين';
    if (days <= 10) return 'باقي $days أيام';
    return 'باقي $days يوم';
  }
  if (remainBytes >= 0) return humanData(remainBytes);
  if (remainSec >= 0) return humanDuration(remainSec);
  return 'بدون حد';
}

class HotspotSettings {
  final String netName;
  final String phone;
  final String note;
  final bool execDisabled; // قفل /api/exec من الإعدادات
  const HotspotSettings({
    this.netName = '',
    this.phone = '',
    this.note = '',
    this.execDisabled = false,
  });

  factory HotspotSettings.fromJson(Map<String, dynamic> j) {
    return HotspotSettings(
      netName: (j['net_name'] ?? '').toString(),
      phone: (j['phone'] ?? '').toString(),
      note: (j['note'] ?? '').toString(),
      execDisabled: j['exec_disabled'] == true,
    );
  }

  Map<String, dynamic> toJson() => {
        'net_name': netName,
        'phone': phone,
        'note': note,
        'exec_disabled': execDisabled,
      };
}

class Stats {
  final int total;
  final int newCards;
  final int active;
  final int used;
  final int expired;
  final int disabled;
  final int online;
  const Stats({
    this.total = 0,
    this.newCards = 0,
    this.active = 0,
    this.used = 0,
    this.expired = 0,
    this.disabled = 0,
    this.online = 0,
  });

  factory Stats.fromJson(Map<String, dynamic> j) => Stats(
        total: _i(j['total']),
        newCards: _i(j['new']),
        active: _i(j['active']),
        used: _i(j['used']),
        expired: _i(j['expired']),
        disabled: _i(j['disabled']),
        online: _i(j['online']),
      );
}

int _i(dynamic v) {
  if (v == null) return 0;
  if (v is int) return v;
  if (v is double) return v.round();
  return int.tryParse(v.toString()) ?? 0;
}

double _d(dynamic v) {
  if (v == null) return 0;
  if (v is num) return v.toDouble();
  return double.tryParse(v.toString()) ?? 0;
}

String kbpsToMbps(int kbps) {
  final m = kbps / 1024;
  return m >= 10 ? m.toStringAsFixed(0) : m.toStringAsFixed(m == m.roundToDouble() ? 0 : 1);
}

/// تقسيم الأكواد الملصوقة في خانة الاستيراد: سطر جديد، فاصلة، فاصلة منقوطة، أو مسافة.
List<String> parseCodeList(String raw) => raw
    .split(RegExp(r'[\s,;]+'))
    .map((e) => e.trim())
    .where((e) => e.isNotEmpty)
    .toList();

String humanBytes(int bytes) {
  if (bytes < 0) return 'بدون حد';
  const mb = 1024 * 1024;
  if (bytes >= 1024 * mb) return '${(bytes / (1024 * mb)).toStringAsFixed(2)} جيجا';
  if (bytes >= mb) return '${(bytes / mb).toStringAsFixed(0)} ميجا';
  return '${(bytes / 1024).toStringAsFixed(0)} كيلو';
}

/// بيانات الكروت: زي humanBytes بس الجيجا = 1000 ميجا، زي ما البروفايل متكتب
/// (كارت 10000 ميجا = «10 جيجا» مش «9.77 جيجا»).
String humanData(int bytes) {
  const mb = 1024 * 1024;
  if (bytes < 1000 * mb) return humanBytes(bytes);
  final s = (bytes / (1000 * mb)).toStringAsFixed(2);
  return '${s.replaceFirst(RegExp(r'\.?0+$'), '')} جيجا';
}

/// سرعة لحظية: بايت/ثانية → «3.2 ميجا» أو «512 كيلو»
String humanRate(int bytesPerSec) {
  if (bytesPerSec <= 0) return '0';
  final bits = bytesPerSec * 8;
  if (bits >= 1000 * 1000) return '${(bits / (1000 * 1000)).toStringAsFixed(1)} ميجا';
  return '${(bits / 1000).toStringAsFixed(0)} كيلو';
}

String humanDuration(int seconds) {
  if (seconds < 0) return 'بدون حد';
  final h = seconds ~/ 3600;
  final m = (seconds % 3600) ~/ 60;
  if (h > 0) return '$h:${m.toString().padLeft(2, '0')} ساعة';
  return '$m دقيقة';
}

String humanSince(int epochSeconds) {
  if (epochSeconds <= 0) return '—';
  final d = DateTime.fromMillisecondsSinceEpoch(epochSeconds * 1000);
  String two(int n) => n.toString().padLeft(2, '0');
  return '${d.day}/${d.month} ${two(d.hour)}:${two(d.minute)}';
}

/// ملف أو مجلد على الراوتر
class RemoteFile {
  final String name;
  final String path;
  final bool dir;
  final int size;
  final int mtime;
  final String mode;
  const RemoteFile(this.name, this.path, this.dir, this.size, this.mtime, this.mode);

  factory RemoteFile.fromJson(Map<String, dynamic> j) => RemoteFile(
        (j['name'] ?? '').toString(),
        (j['path'] ?? '').toString(),
        j['dir'] == true,
        (j['size'] as num?)?.toInt() ?? 0,
        (j['mtime'] as num?)?.toInt() ?? 0,
        (j['mode'] ?? '').toString(),
      );

  String get sizeLabel => dir ? '' : humanBytes(size);
}

class FileListing {
  final String path;
  final String parent;
  final List<RemoteFile> entries;
  const FileListing(this.path, this.parent, this.entries);
}

class ExecResult {
  final int code;
  final String output;
  final bool truncated;
  final String note;
  const ExecResult(this.code, this.output, this.truncated, this.note);
}

class PortalDesign {
  final String login;
  final String status;
  final String prices;
  final String defLogin;
  final String defStatus;
  final String defPrices;
  final List<String> vars;
  final List<String> rowVars;
  const PortalDesign(this.login, this.status, this.prices, this.defLogin, this.defStatus,
      this.defPrices, this.vars, this.rowVars);
}

/// ميجا → كيلوبت/ث (1024 كيلو = 1 ميجا)
int mbpsToKbps(String text) {
  final v = double.tryParse(text.trim().replaceAll(',', '.')) ?? 0;
  return (v * 1024).round();
}

/// كيلوبت/ث → نص ميجا من غير أصفار زيادة
String kbpsToMbpsText(int kbps) {
  if (kbps <= 0) return '0';
  final v = kbps / 1024.0;
  if (v == v.roundToDouble()) return '${v.round()}';
  return v.toStringAsFixed(1);
}

/// أيام → دقايق (اليوم 24 ساعة)
int daysToMin(String text) {
  final v = double.tryParse(text.trim().replaceAll(',', '.')) ?? 0;
  return (v * 1440).round();
}

/// دقايق → نص أيام
String minToDaysText(int min) {
  if (min <= 0) return '0';
  final v = min / 1440.0;
  if (v == v.roundToDouble()) return '${v.round()}';
  return v.toStringAsFixed(1);
}


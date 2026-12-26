import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show rootBundle;
import 'package:pdf/widgets.dart' as pw;

import 'api.dart';
import 'app_paths.dart';
import 'layout.dart';
import 'discovery.dart';
import 'discovery_ui.dart';
import 'files_screen.dart';
import 'portal_screen.dart';
import 'reports_screen.dart';
import 'terminal_screen.dart';
import 'models.dart';
import 'secrets.dart';
import 'sheet.dart';

void main() async {
  // لازم قبل أي حاجة: بنحدد مجلد الحفظ (على الموبايل غير ويندوز)
  WidgetsFlutterBinding.ensureInitialized();
  await AppPaths.init();
  runApp(const HotspotApp());
}

const kBlue = Color(0xFF0B63A8);
const kDark = Color(0xFF16456E);
const kBg = Color(0xFFEEF1F5);

class AppConfig {
  String base;
  String token;

  /// لو مقفول، التوكن مش بيتكتب على الديسك خالص (بيفضل في الذاكرة للجلسة)
  bool remember;
  AppConfig({this.base = 'http://192.168.1.1:8080', this.token = '', this.remember = true});

  static File _file() {
    return File('${AppPaths.dir}${Platform.pathSeparator}config.json');
  }

  static Future<AppConfig> load() async {
    try {
      final f = _file();
      if (await f.exists()) {
        final j = jsonDecode(await f.readAsString()) as Map<String, dynamic>;
        // v2: التوكن متشفر في token_enc. v1 القديم كان token نص مكشوف — بنقراه مرة واحدة
        // وبنعيد كتابته متشفر أول ما يتحفظ.
        var token = (j['token'] ?? '').toString();
        final enc = (j['token_enc'] ?? '').toString();
        if (enc.isNotEmpty) {
          token = await SecretBox.open(enc) ?? '';
        }
        return AppConfig(
          base: (j['base'] ?? 'http://192.168.1.1:8080').toString(),
          token: token,
          remember: j['remember'] != false,
        );
      }
    } catch (_) {}
    return AppConfig();
  }

  /// بترجع null لو اتحفظ، أو نص الخطأ لو الحفظ فشل (مش بنبلعه).
  Future<String?> save() async {
    try {
      final f = _file();
      // لو "افتحني" مقفول مش بنكتب التوكن على الديسك خالص.
      // ولو مفتوح، بيتكتب متشفر بمفتاح الجهاز — مفيش توكن نص مكشوف في الملف.
      final saved = remember ? await SecretBox.seal(token) : '';
      await f.writeAsString(jsonEncode({
        'base': base,
        'v': 2,
        'token_enc': saved,
        'remember': remember,
      }));
      await _restrict(f.path);
      return null;
    } catch (e) {
      return 'مش قادرين نحفظ الإعدادات في config.json: $e';
    }
  }

  /// الملف فيه توكن، فبنقفل صلاحياته على المالك بس (مش على ويندوز)
  static Future<void> _restrict(String path) async {
    if (Platform.isWindows) return;
    try {
      await Process.run('chmod', ['600', path]);
    } catch (_) {}
  }
}

class HotspotApp extends StatefulWidget {
  const HotspotApp({super.key});
  @override
  State<HotspotApp> createState() => _HotspotAppState();
}

class _HotspotAppState extends State<HotspotApp> {
  AppConfig? _config;
  final _messenger = GlobalKey<ScaffoldMessengerState>();

  void _showSaveError(String? err) {
    if (err == null) return;
    _messenger.currentState?.showSnackBar(SnackBar(
      content: Text(err),
      backgroundColor: Colors.red.shade700,
      duration: const Duration(seconds: 8),
    ));
  }

  @override
  void initState() {
    super.initState();
    AppConfig.load().then((c) => setState(() => _config = c));
  }

  @override
  Widget build(BuildContext context) {
    final theme = ThemeData(
      useMaterial3: true,
      colorScheme: ColorScheme.fromSeed(seedColor: kBlue),
      scaffoldBackgroundColor: kBg,
      visualDensity: VisualDensity.compact,
      // على الموبايل النوافذ بتاخد عرض الشاشة؛ على الويندوز الحجم لسه على المحتوى
      dialogTheme: const DialogThemeData(
        insetPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 24),
      ),
    );
    return MaterialApp(
      scaffoldMessengerKey: _messenger,
      title: 'مدير كروت الواي فاي',
      debugShowCheckedModeBanner: false,
      theme: theme,
      builder: (context, child) =>
          Directionality(textDirection: TextDirection.rtl, child: child ?? const SizedBox()),
      home: _config == null
          ? const Scaffold(body: Center(child: CircularProgressIndicator()))
          : (_config!.token.isEmpty
              ? SetupScreen(
                  config: _config!,
                  onSaved: (c) => setState(() => _config = c),
                )
              : Shell(
                  config: _config!,
                  onChangeConfig: (c) async {
                    final err = await c.save();
                    setState(() => _config = c);
                    _showSaveError(err);
                  },
                )),
    );
  }
}

InputDecoration _dec(String label, {String? hint, Widget? suffix}) => InputDecoration(
      labelText: label,
      hintText: hint,
      isDense: true,
      suffixIcon: suffix,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(8)),
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 14),
    );

class SetupScreen extends StatefulWidget {
  final AppConfig config;
  final ValueChanged<AppConfig> onSaved;
  const SetupScreen({super.key, required this.config, required this.onSaved});
  @override
  State<SetupScreen> createState() => _SetupScreenState();
}

class _SetupScreenState extends State<SetupScreen> {
  late final TextEditingController _base = TextEditingController(text: widget.config.base);
  late final TextEditingController _token = TextEditingController(text: widget.config.token);
  String? _error;
  bool _busy = false;

  /// عنوان النسخ القديمة — لو الخانة لسه عليه بنلف على الشبكة لوحدنا
  static const _oldDefault = 'http://192.168.1.1:8080';
  bool _finding = false;
  String? _findMsg;

  @override
  void initState() {
    super.initState();
    // زي Winbox: أول ما تفتح، لو العنوان لسه الافتراضي أو فاضي، بندوّر عليه
    // لوحدنا ونكتبه في الخانة.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final t = _base.text.trim();
      if (t.isEmpty || t == _oldDefault) _find(silent: true);
    });
  }

  /// البحث عن الراوتر. silent = من غير نافذة، بس يكتب العنوان في الخانة.
  Future<void> _find({bool silent = false}) async {
    if (_finding || _busy) return;
    if (!silent) {
      final base = await findRouterAddress(context,
          port: RouterDiscovery.portFromAddress(_base.text));
      if (!mounted || base == null) return;
      setState(() {
        _base.text = base;
        _findMsg = 'لقيناه على $base — اكتب كلمة السر ودوس اتصال';
        _error = null;
      });
      return;
    }
    setState(() {
      _finding = true;
      _findMsg = 'بندور على الراوتر في الشبكة...';
    });
    try {
      final hits = await RouterDiscovery.scan(
        port: RouterDiscovery.portFromAddress(_base.text),
      );
      if (!mounted) return;
      if (hits.isEmpty) {
        setState(() => _findMsg =
            'مالقيناش الراوتر لوحده. اكتب عنوانه، أو دوس «دوّر عليه» وجرّب تاني.');
      } else if (hits.length == 1) {
        setState(() {
          _base.text = hits.first.base;
          _findMsg = 'لقيناه لوحده: ${hits.first.base} — اكتب كلمة السر ودوس اتصال';
        });
      } else {
        setState(() => _findMsg =
            'لقينا ${hits.length} أجهزة على الشبكة — دوس «دوّر عليه» واختار الراوتر.');
      }
    } catch (e) {
      if (mounted) setState(() => _findMsg = 'البحث اتوقف: $e');
    } finally {
      if (mounted) setState(() => _finding = false);
    }
  }

  Future<void> _connect() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final api = Api(base: _base.text, token: _token.text);
      final p = await api.ping();
      final c = AppConfig(base: _base.text, token: _token.text, remember: true);
      final err = await c.save();
      if (!mounted) return;
      widget.onSaved(c);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('اتصلنا بالجهاز (نسخة ${p.version})')),
      );
      if (err != null) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          content: Text(err),
          backgroundColor: Colors.red.shade700,
          duration: const Duration(seconds: 8),
        ));
      }
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 460),
            child: Card(
              elevation: 3,
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const Text('مدير كروت الواي فاي',
                        style: TextStyle(fontSize: 22, fontWeight: FontWeight.bold, color: kDark)),
                    const SizedBox(height: 6),
                    const Text('عنوان الجهاز بيتلاقى لوحده زي Winbox — اكتب كلمة السر بس',
                        style: TextStyle(fontSize: 13, color: Colors.black54)),
                    const SizedBox(height: 20),
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: TextField(
                            controller: _base,
                            decoration: _dec('عنوان الجهاز', hint: '192.168.1.5:8080'),
                            textInputAction: TextInputAction.next,
                            autofocus: true,
                          ),
                        ),
                        const SizedBox(width: 8),
                        SizedBox(
                          height: 48,
                          child: OutlinedButton.icon(
                            onPressed: (_busy || _finding) ? null : () => _find(),
                            icon: _finding
                                ? const SizedBox(
                                    height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                                : const Icon(Icons.wifi_find, size: 18),
                            label: const Text('دوّر عليه'),
                          ),
                        ),
                      ],
                    ),
                    if (_findMsg != null) ...[
                      const SizedBox(height: 6),
                      Text(_findMsg!, style: const TextStyle(fontSize: 12, color: Colors.black54)),
                    ],
                    const SizedBox(height: 12),
                    TextField(
                      controller: _token,
                      decoration: _dec('كلمة السر'),
                      obscureText: true,
                      textInputAction: TextInputAction.done,
                      onSubmitted: (_) => _connect(),
                    ),
                    if (_error != null) ...[
                      const SizedBox(height: 12),
                      Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 13)),
                    ],
                    const SizedBox(height: 18),
                    FilledButton(
                      onPressed: _busy ? null : _connect,
                      style: FilledButton.styleFrom(padding: const EdgeInsets.symmetric(vertical: 16)),
                      child: _busy
                          ? const SizedBox(
                              height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2))
                          : const Text('اتصال'),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class Shell extends StatefulWidget {
  final AppConfig config;
  final Future<void> Function(AppConfig) onChangeConfig;
  const Shell({super.key, required this.config, required this.onChangeConfig});
  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  late Api _api = Api(base: widget.config.base, token: widget.config.token);
  int _tab = 0;
  final _scaffoldKey = GlobalKey<ScaffoldState>();
  Stats _stats = const Stats();
  bool _online = false;
  Timer? _timer;
  final _vouchersKey = GlobalKey<_VouchersScreenState>();

  static const _tabs = [
    'المتصلين',
    'الكروت',
    'البروفايلات',
    'توليد كروت',
    'تصميم البوابة',
    'التقارير',
    'الملفات',
    'الطرفية',
    'الإعدادات',
  ];

  @override
  void initState() {
    super.initState();
    _refreshStats();
    _timer = Timer.periodic(const Duration(seconds: 15), (_) => _refreshStats());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  /// مؤشر «متصل/مش متصل»: آخر طلب للراوتر نجح ولا فشل. مش nds_ok — ده عن
  /// قراءة ndsctl جوه الراوتر، وممكن يفشل لحظة والراوتر شغال تمام.
  void _setOnline(bool v) {
    if (!mounted || _online == v) return;
    setState(() => _online = v);
  }

  Future<void> _refreshStats() async {
    try {
      final p = await _api.ping();
      if (!mounted) return;
      setState(() {
        _stats = p.stats;
        _online = true; // وصلنا رد من الراوتر = متصل
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _online = false);
    }
  }

  /// بيتنده لما البروفايلات تتغيّر (إضافة/تعديل/حذف) عشان تاب "توليد كروت"
  /// يحدّث قايمته هو كمان، مش بس بعد إعادة فتح البرنامج.
  void _onProfilesChanged() {
    _refreshStats();
    _vouchersKey.currentState?._loadProfiles();
  }

  Future<void> _showHealth() async {
    Map<String, dynamic> d;
    try {
      d = await _api.system();
    } catch (e) {
      _toast('مش قادر أقرا حالة الراوتر: $e', error: true);
      return;
    }
    if (!mounted) return;
    final svc = ((d['services'] ?? {}) as Map).cast<String, dynamic>();
    final up = (d['uptime_sec'] as num?)?.toInt() ?? 0;
    final memTotal = (d['mem_total_kb'] as num?)?.toInt() ?? 0;
    final memAvail = (d['mem_avail_kb'] as num?)?.toInt() ?? 0;
    final diskTotal = (d['disk_total'] as num?)?.toInt() ?? 0;
    final diskFree = (d['disk_free'] as num?)?.toInt() ?? 0;
    String line(String k, String v) => '$k: $v';
    showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('صحة الراوتر'),
        content: SizedBox(
          width: dlgW(ctx, 460),
          child: SelectableText(
            [
              line('النسخة', '${d['version']}'),
              line('شغال من', humanDuration(up)),
              line('الحمل', '${d['load']}'),
              line('الحرارة', '${d['temp_c']} °C'),
              line('الذاكرة', 'فاضي ${humanBytes(memAvail * 1024)} من ${humanBytes(memTotal * 1024)}'),
              line('التخزين', 'فاضي ${humanBytes(diskFree)} من ${humanBytes(diskTotal)}'),
              line('openNDS', '${svc['opennds']}'),
              line('dnsmasq', '${svc['dnsmasq']}'),
              line('خدمة الكروت', '${svc['hotspotd']}'),
            ].join('\n'),
            style: const TextStyle(fontFamily: 'Consolas', fontSize: 13, height: 1.6),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('تمام')),
        ],
      ),
    );
  }

  void _toast(String msg, {bool error = false}) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(
      content: Text(msg),
      backgroundColor: error ? Colors.red.shade700 : null,
      duration: const Duration(seconds: 3),
    ));
  }

  /// بيدوّر على الراوتر في الشبكة، ولو لقى عنوان غير اللي متظبط بينقل عليه
  /// على طول بنفس كلمة السر — زي Winbox.
  Future<void> _findAndSwitch() async {
    final base = await findRouterAddress(context,
        port: RouterDiscovery.portFromAddress(widget.config.base));
    if (!mounted || base == null) return;
    if (base == widget.config.base) {
      _toast('هو ده نفس العنوان اللي متظبط — بنجرب نوصل تاني');
      _refreshStats();
      return;
    }
    final c = AppConfig(
      base: base,
      token: widget.config.token,
      remember: widget.config.remember,
    );
    setState(() => _api = Api(base: base, token: widget.config.token));
    await widget.onChangeConfig(c);
    if (!mounted) return;
    _toast('بقينا على $base');
    _refreshStats();
  }

  @override
  Widget build(BuildContext context) {
    final narrow = isNarrow(context);
    return Scaffold(
      key: _scaffoldKey,
      // على الموبايل: قايمة جانبية + AppBar حقيقي، ومفيش شريط تابات
      drawer: narrow ? _drawer() : null,
      appBar: narrow ? _phoneAppBar() : null,
      body: narrow
          ? SafeArea(top: false, child: _body())
          : Column(
              children: [
                _header(),
                _tabBar(),
                Expanded(child: _body()),
              ],
            ),
    );
  }

  /// التابات. على الموبايل: تاب المتصلين ليه تصميم مدمج، والباقي بعرض ثابت بيتسحب يمين وشمال
  Widget _body() {
    final stack = IndexedStack(
              index: _tab,
              children: [
                ActiveScreen(
                    api: _api, toast: _toast, onChanged: _refreshStats, onNet: _setOnline),
                CardsScreen(api: _api, toast: _toast, onChanged: _refreshStats),
                ProfilesScreen(api: _api, toast: _toast, onChanged: _onProfilesChanged),
                VouchersScreen(key: _vouchersKey, api: _api, toast: _toast, onChanged: _refreshStats),
                PortalScreen(api: _api, toast: _toast),
                ReportsScreen(api: _api, toast: _toast),
                FilesScreen(api: _api, toast: _toast),
                TerminalScreen(api: _api, toast: _toast),
                SettingsScreen(
                  api: _api,
                  toast: _toast,
                  remember: widget.config.remember,
                  onChangeConfig: (base, token, {bool remember = true}) async {
                    setState(() => _api = Api(base: base, token: token));
                    await widget.onChangeConfig(
                        AppConfig(base: base, token: token, remember: remember));
                    _refreshStats();
                  },
                ),
              ],
            );
    return stack;
  }

  /// مؤشر الاتصال بالراوتر (نقطة + كلمة)، بيستخدم في الهيدر والـ AppBar
  Widget _statusPill({bool withBase = false}) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(20),
        ),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          Container(
            width: 8,
            height: 8,
            decoration: BoxDecoration(
              color: _online ? const Color(0xFF3DDC84) : Colors.orangeAccent,
              shape: BoxShape.circle,
            ),
          ),
          const SizedBox(width: 7),
          Text(_online ? 'متصل' : 'مش متصل',
              style: const TextStyle(
                  color: Color(0xFFD6E8F7), fontSize: 12, fontWeight: FontWeight.bold)),
          if (withBase) ...[
            const SizedBox(width: 6),
            Text(widget.config.base,
                style: const TextStyle(color: Color(0xFFB9D3E8), fontSize: 11.5)),
          ],
        ]),
      );

  /// AppBar حقيقي على الموبايل: بيفضل تحت شريط الحالة والنوتش
  PreferredSizeWidget _phoneAppBar() => AppBar(
        backgroundColor: const Color(0xFF16456E),
        foregroundColor: Colors.white,
        elevation: 0,
        toolbarHeight: 54,
        titleSpacing: 0,
        flexibleSpace: Container(
          decoration: const BoxDecoration(
            gradient: LinearGradient(colors: [Color(0xFF16456E), Color(0xFF0F3453)]),
          ),
        ),
        title: Text(_tabs[_tab],
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
                fontSize: 15, fontWeight: FontWeight.bold, color: Colors.white)),
        actions: [
          Center(child: _statusPill()),
          const SizedBox(width: 8),
          IconButton(
            tooltip: 'دوّر على الراوتر في الشبكة (زي Winbox)',
            onPressed: _findAndSwitch,
            icon: const Icon(Icons.wifi_find, color: Colors.white, size: 19),
          ),
          IconButton(
            tooltip: 'صحة الراوتر',
            onPressed: _showHealth,
            icon: const Icon(Icons.monitor_heart_outlined, color: Colors.white, size: 19),
          ),
          const SizedBox(width: 4),
        ],
      );

  /// القايمة الجانبية على الموبايل: كل التابات + اللي شغال دلوقتي
  Widget _drawer() {
    const icons = [
      Icons.wifi_tethering,
      Icons.credit_card,
      Icons.tune,
      Icons.confirmation_number_outlined,
      Icons.web_outlined,
      Icons.insights_outlined,
      Icons.folder_outlined,
      Icons.terminal,
      Icons.settings_outlined,
    ];
    return Drawer(
      child: SafeArea(
        child: Column(
        children: [
          Container(
            width: double.infinity,
            padding: const EdgeInsets.fromLTRB(16, 20, 16, 16),
            decoration: const BoxDecoration(
              gradient: LinearGradient(colors: [Color(0xFF16456E), Color(0xFF0F3453)]),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      width: 30,
                      height: 30,
                      decoration: BoxDecoration(
                          color: const Color(0xFF2EA3FF),
                          borderRadius: BorderRadius.circular(8)),
                      alignment: Alignment.center,
                      child: const Text('و',
                          style: TextStyle(
                              fontWeight: FontWeight.w900, color: Color(0xFF06243D))),
                    ),
                    const SizedBox(width: 10),
                    const Expanded(
                      child: Text('مدير كروت الواي فاي',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                              color: Colors.white,
                              fontWeight: FontWeight.bold,
                              fontSize: 15)),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Container(
                      width: 8,
                      height: 8,
                      decoration: BoxDecoration(
                        color: _online ? const Color(0xFF3DDC84) : Colors.orangeAccent,
                        shape: BoxShape.circle,
                      ),
                    ),
                    const SizedBox(width: 7),
                    Text(_online ? 'متصل' : 'مش متصل',
                        style: const TextStyle(
                            color: Color(0xFFD6E8F7),
                            fontSize: 12,
                            fontWeight: FontWeight.bold)),
                    const SizedBox(width: 8),
                    Flexible(
                      child: Text(widget.config.base,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                              color: Color(0xFFB9D3E8), fontSize: 11.5)),
                    ),
                  ],
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              padding: EdgeInsets.zero,
              children: List.generate(_tabs.length, (i) {
                final active = _tab == i;
                return ListTile(
                  selected: active,
                  selectedTileColor: kBlue.withValues(alpha: 0.10),
                  leading: Icon(icons[i],
                      size: 20, color: active ? kBlue : const Color(0xFF40556B)),
                  title: Text(_tabs[i],
                      style: TextStyle(
                          fontSize: 13.5,
                          fontWeight: active ? FontWeight.bold : FontWeight.w500,
                          color: active ? kBlue : const Color(0xFF23384B))),
                  trailing: active
                      ? const Icon(Icons.check_circle, size: 18, color: kBlue)
                      : null,
                  onTap: () {
                    _scaffoldKey.currentState?.closeDrawer();
                    setState(() => _tab = i);
                  },
                );
              }),
            ),
          ),
        ],
        ),
      ),
    );
  }

  Widget _header() {
    final narrow = isNarrow(context);
    return Container(
      height: narrow ? 50 : 58,
      padding: EdgeInsets.symmetric(horizontal: narrow ? 10 : 16),
      decoration: const BoxDecoration(
        gradient: LinearGradient(colors: [Color(0xFF16456E), Color(0xFF0F3453)]),
      ),
      child: Row(
        children: [
          if (narrow) ...[
            InkWell(
              onTap: () => _scaffoldKey.currentState?.openDrawer(),
              borderRadius: BorderRadius.circular(8),
              child: Container(
                width: 34,
                height: 34,
                alignment: Alignment.center,
                child: const Icon(Icons.menu, color: Colors.white, size: 22),
              ),
            ),
            const SizedBox(width: 6),
          ] else ...[
            Container(
              width: 30,
              height: 30,
              decoration: BoxDecoration(color: const Color(0xFF2EA3FF), borderRadius: BorderRadius.circular(8)),
              alignment: Alignment.center,
              child: const Text('و', style: TextStyle(fontWeight: FontWeight.w900, color: Color(0xFF06243D))),
            ),
            const SizedBox(width: 10),
          ],
          if (narrow)
            Expanded(
              child: Text(_tabs[_tab],
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      color: Colors.white,
                      fontWeight: FontWeight.bold,
                      fontSize: 14)),
            )
          else
            Text('مدير كروت الواي فاي',
                style: const TextStyle(
                    color: Colors.white,
                    fontWeight: FontWeight.bold,
                    fontSize: 15)),
          SizedBox(width: narrow ? 8 : 14),
          _statusPill(withBase: !narrow),
          if (!narrow) const Spacer(),
          IconButton(
            tooltip: 'دوّر على الراوتر في الشبكة (زي Winbox)',
            onPressed: _findAndSwitch,
            padding: narrow ? EdgeInsets.zero : null,
            constraints: narrow ? const BoxConstraints(minWidth: 34, minHeight: 34) : null,
            icon: const Icon(Icons.wifi_find, color: Colors.white, size: 18),
          ),
          const SizedBox(width: 4),
          IconButton(
            tooltip: 'صحة الراوتر',
            onPressed: _showHealth,
            padding: narrow ? EdgeInsets.zero : null,
            constraints: narrow ? const BoxConstraints(minWidth: 34, minHeight: 34) : null,
            icon: const Icon(Icons.monitor_heart_outlined, color: Colors.white, size: 18),
          ),
          const SizedBox(width: 4),
          if (!isNarrow(context)) ...[
            _statPill('كروت', '${_stats.total}'),
            const SizedBox(width: 8),
            _statPill('متصل', '${_stats.online}'),
            const SizedBox(width: 8),
            _statPill('جديد', '${_stats.newCards}'),
          ],
        ],
      ),
    );
  }

  Widget _statPill(String k, String v) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.10),
          borderRadius: BorderRadius.circular(9),
        ),
        child: Row(children: [
          Text(v, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.bold, fontSize: 14)),
          const SizedBox(width: 6),
          Text(k, style: const TextStyle(color: Color(0xFFB9D3E8), fontSize: 11.5)),
        ]),
      );

  Widget _tabBar() {
    final narrow = isNarrow(context);
    final tabs = List.generate(_tabs.length, (i) {
          final active = _tab == i;
          return GestureDetector(
            onTap: () => setState(() => _tab = i),
            child: Container(
              margin: const EdgeInsets.only(top: 6, left: 3),
              padding: EdgeInsets.symmetric(
                  horizontal: narrow ? 10 : 22, vertical: narrow ? 8 : 10),
              decoration: BoxDecoration(
                color: active ? Colors.white : const Color(0xFFCFD9E4),
                borderRadius: const BorderRadius.vertical(top: Radius.circular(8)),
                border: active
                    ? const Border(bottom: BorderSide(color: kBlue, width: 3))
                    : null,
              ),
              child: Text(
                _tabs[i],
                style: TextStyle(
                  fontSize: narrow ? 12.5 : 13.5,
                  fontWeight: FontWeight.bold,
                  color: active ? kBlue : const Color(0xFF40556B),
                ),
              ),
            ),
          );
    });
    return Container(
      color: const Color(0xFFDBE2EA),
      padding: EdgeInsets.symmetric(horizontal: narrow ? 6 : 12),
      child: narrow
          ? Wrap(spacing: 3, children: tabs)
          : SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(children: tabs),
            ),
    );
  }
}

// ---------------------------------------------------------------- ACTIVE

class ActiveScreen extends StatefulWidget {
  final Api api;
  final void Function(String, {bool error}) toast;
  final VoidCallback onChanged;

  /// onNet: نتيجة آخر طلب فعلي للراوتر (نجح/فشل). ده مصدر مؤشر «متصل/مش متصل»
  /// في الهيدر — قبل كده كان جاي من nds_ok بتاع /api/ping، فكان بيقول «مش
  /// متصل» والتليفون شايف ٦ متصلين (ndsctl بيرد متأخر أو بيفشل لحظة، والطلب
  /// اللي جاله بيانات ناجح). آخر طلب هو اللي يحكم.
  final void Function(bool)? onNet;
  const ActiveScreen(
      {super.key,
      required this.api,
      required this.toast,
      required this.onChanged,
      this.onNet});
  @override
  State<ActiveScreen> createState() => _ActiveScreenState();
}

class _ActiveScreenState extends State<ActiveScreen> {
  List<ActiveItem> _items = [];
  bool _loading = true;
  String? _error;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _load();
    // كل ثانية: السيرفر بيقرأ السرعة من عدّاداته الجاهزة، فالطلب خفيف
    _timer = Timer.periodic(const Duration(seconds: 1), (_) => _load(silent: true));
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _load({bool silent = false}) async {
    if (!silent) setState(() => _loading = true);
    try {
      final items = await widget.api.active();
      widget.onNet?.call(true);
      if (!mounted) return;
      setState(() {
        _items = items;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      widget.onNet?.call(false);
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  Future<void> _kick(ActiveItem it) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('قطع الاتصال'),
        content: Text('تقطع ${it.mac} عن الإنترنت؟'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.red.shade700),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('اقطع'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.kick(it.mac);
      widget.toast('تم قطع ${it.mac}');
      widget.onChanged();
      await _load(silent: true);
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  /// صف مضغوط للموبايل: بدل 7 أعمدة ثابتة، سطرين واضحين
  Widget _compactRow(ActiveItem it, int elapsed) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(children: [
          const Icon(Icons.wifi, color: Color(0xFF177A45), size: 18),
          const SizedBox(width: 8),
          Text(it.code,
              style: const TextStyle(
                  fontFamily: 'monospace', fontWeight: FontWeight.bold, fontSize: 15)),
          const SizedBox(width: 8),
          Expanded(
            child: Text(it.profileName,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 12.5, color: Colors.black54)),
          ),
          TextButton(
            onPressed: () => _kick(it),
            style: TextButton.styleFrom(
              foregroundColor: Colors.red.shade700,
              minimumSize: const Size(0, 32),
              padding: const EdgeInsets.symmetric(horizontal: 10),
            ),
            child: const Text('قطع', style: TextStyle(fontSize: 12.5)),
          ),
        ]),
        Text('${it.mac} · ${it.ip}',
            style: const TextStyle(
                fontFamily: 'monospace', fontSize: 11.5, color: Colors.black54)),
        const SizedBox(height: 3),
        Text('${humanDuration(elapsed)} · ${humanBytes(it.cardUsedBytes)} · ${it.remainLabel}',
            style: const TextStyle(fontSize: 12, color: Colors.black87)),
        const SizedBox(height: 2),
        Row(children: [
          const Icon(Icons.download, size: 14, color: Color(0xFF177A45)),
          const SizedBox(width: 3),
          Text(humanRate(it.downBps),
              style: const TextStyle(
                  fontFamily: 'monospace', fontSize: 12.5, fontWeight: FontWeight.bold)),
          const SizedBox(width: 12),
          const Icon(Icons.upload, size: 14, color: Color(0xFF54697D)),
          const SizedBox(width: 3),
          Text(humanRate(it.upBps),
              style: const TextStyle(
                  fontFamily: 'monospace', fontSize: 12.5, fontWeight: FontWeight.bold)),
          const SizedBox(width: 6),
          const Text('دلوقتي', style: TextStyle(fontSize: 11, color: Colors.black45)),
        ]),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(children: [
            FilledButton.icon(
              onPressed: () => _load(),
              icon: const Icon(Icons.refresh, size: 18),
              label: const Text('تحديث'),
            ),
            const SizedBox(width: 10),
            Text('${_items.length} متصل الآن',
                style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14, color: kDark)),
            const Spacer(),
            if (!isNarrow(context))
              const Text('السرعة بتتحدث كل ثانية', style: TextStyle(fontSize: 12, color: Colors.black45)),
          ]),
          const SizedBox(height: 10),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 13)),
            ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _items.isEmpty
                    ? const Center(
                        child: Text('مفيش حد متصل دلوقتي',
                            style: TextStyle(color: Colors.black45, fontSize: 15)))
                    : ListView.separated(
                        itemCount: _items.length,
                        separatorBuilder: (_, __) => const SizedBox(height: 8),
                        itemBuilder: (ctx, i) {
                          final it = _items[i];
                          // المدة بتيجي من آخر قراءة للسيرفر (last_seen) مش من ساعة الجهاز
                          final serverNow =
                              it.lastSeen > it.start ? it.lastSeen : it.start;
                          final elapsed = serverNow - it.start;
                          return Card(
                            elevation: 0,
                            shape: RoundedRectangleBorder(
                              side: const BorderSide(color: Color(0xFFDDE5EE)),
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: Padding(
                              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                              child: isNarrow(ctx)
                                  ? _compactRow(it, elapsed)
                                  : Row(children: [
                                const Icon(Icons.wifi, color: Color(0xFF177A45), size: 20),
                                const SizedBox(width: 10),
                                SizedBox(
                                  width: 120,
                                  child: Text(it.code,
                                      style: const TextStyle(
                                          fontFamily: 'monospace',
                                          fontWeight: FontWeight.bold,
                                          fontSize: 15)),
                                ),
                                SizedBox(
                                    width: 130,
                                    child: Text(it.profileName,
                                        style: const TextStyle(fontSize: 13))),
                                SizedBox(
                                  width: 150,
                                  child: Text(it.mac,
                                      style: const TextStyle(
                                          fontFamily: 'monospace',
                                          fontSize: 12.5,
                                          color: Colors.black54)),
                                ),
                                SizedBox(
                                  width: 110,
                                  child: Text(it.ip,
                                      style: const TextStyle(
                                          fontFamily: 'monospace',
                                          fontSize: 12.5,
                                          color: Colors.black54)),
                                ),
                                SizedBox(
                                  width: 110,
                                  child: Text(humanDuration(elapsed),
                                      style: const TextStyle(fontSize: 13)),
                                ),
                                // استهلاك الكارت كله وباقي الباقة — من غير ما تروح لتاب الكروت
                                SizedBox(
                                  width: 105,
                                  child: Text(humanBytes(it.cardUsedBytes),
                                      style: const TextStyle(
                                          fontFamily: 'monospace', fontSize: 12.5)),
                                ),
                                SizedBox(
                                  width: 120,
                                  child: Text(it.remainLabel,
                                      style: const TextStyle(
                                          fontFamily: 'monospace',
                                          fontSize: 12.5,
                                          color: Color(0xFF177A45))),
                                ),
                                // السرعة اللحظية: نازل وطالع
                                SizedBox(
                                  width: 165,
                                  child: Row(children: [
                                    const Icon(Icons.download,
                                        size: 14, color: Color(0xFF177A45)),
                                    const SizedBox(width: 3),
                                    Text(humanRate(it.downBps),
                                        style: const TextStyle(
                                            fontFamily: 'monospace',
                                            fontSize: 12.5,
                                            fontWeight: FontWeight.bold)),
                                    const SizedBox(width: 10),
                                    const Icon(Icons.upload,
                                        size: 14, color: Color(0xFF54697D)),
                                    const SizedBox(width: 3),
                                    Text(humanRate(it.upBps),
                                        style: const TextStyle(
                                            fontFamily: 'monospace',
                                            fontSize: 12.5,
                                            fontWeight: FontWeight.bold)),
                                  ]),
                                ),
                                const Spacer(),
                                TextButton(
                                  onPressed: () => _kick(it),
                                  style: TextButton.styleFrom(foregroundColor: Colors.red.shade700),
                                  child: const Text('قطع'),
                                ),
                              ]),
                            ),
                          );
                        },
                      ),
          ),
        ],
      ),
    );
  }
}

// ---------------------------------------------------------------- CARDS

class CardsScreen extends StatefulWidget {
  final Api api;
  final void Function(String, {bool error}) toast;
  final VoidCallback onChanged;
  const CardsScreen({super.key, required this.api, required this.toast, required this.onChanged});
  @override
  State<CardsScreen> createState() => _CardsScreenState();
}

class _CardsScreenState extends State<CardsScreen> {
  final TextEditingController _q = TextEditingController();
  String _status = 'all';
  List<CardItem> _cards = [];
  int _total = 0;
  int _allTotal = 0; // العدد كله من غير بحث ولا فلتر
  int _offset = 0;
  static const int _pageSize = 200;
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  bool get _filterActive => _q.text.trim().isNotEmpty || _status != 'all';

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final cards = await widget.api.cards(
          q: _q.text.trim(), status: _status, limit: _pageSize, offset: _offset);
      final total = await widget.api.cardsTotal(q: _q.text.trim(), status: _status);
      // العدد الكلي برضه، عشان السطر يقول «1 من 24» بدل ما الفلتر يبان كأنه مسح
      final all = _filterActive ? await widget.api.cardsTotal() : total;
      if (!mounted) return;
      setState(() {
        _cards = cards;
        _total = total;
        _allTotal = all;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  // سطر العدد: بيقول صريح لما البحث أو الفلتر بيقلّل اللي معروض
  Widget _countLine() {
    final filtered = _filterActive;
    return Row(mainAxisSize: MainAxisSize.min, children: [
      Text(filtered ? '$_total من $_allTotal كارت' : '$_total كارت',
          style: const TextStyle(fontSize: 12.5, color: Colors.black54)),
      if (filtered) ...[
        const SizedBox(width: 4),
        TextButton(
          onPressed: () {
            _q.clear();
            setState(() {
              _status = 'all';
              _offset = 0;
            });
            _load();
          },
          style: TextButton.styleFrom(
              visualDensity: VisualDensity.compact,
              padding: const EdgeInsets.symmetric(horizontal: 6)),
          child: const Text('امسح البحث', style: TextStyle(fontSize: 12)),
        ),
      ],
    ]);
  }

  // تنقل بين صفحات الكروت — القائمة مش بتتقص على أول 300
  Widget _pager() {
    if (_total <= _pageSize) return const SizedBox.shrink();
    final from = _total == 0 ? 0 : _offset + 1;
    final to = (_offset + _cards.length).clamp(0, _total);
    final hasPrev = _offset > 0;
    final hasNext = _offset + _pageSize < _total;
    return Row(mainAxisSize: MainAxisSize.min, children: [
      IconButton(
        tooltip: 'السابق',
        visualDensity: VisualDensity.compact,
        onPressed: hasPrev
            ? () {
                setState(() => _offset = (_offset - _pageSize).clamp(0, _total));
                _load();
              }
            : null,
        icon: const Icon(Icons.chevron_left, size: 20),
      ),
      Text('$from-$to من $_total',
          style: const TextStyle(fontSize: 12.5, color: Colors.black54)),
      IconButton(
        tooltip: 'التالي',
        visualDensity: VisualDensity.compact,
        onPressed: hasNext
            ? () {
                setState(() => _offset = _offset + _pageSize);
                _load();
              }
            : null,
        icon: const Icon(Icons.chevron_right, size: 20),
      ),
    ]);
  }

  Future<void> _disableExpired() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('تعطيل الكروت المنتهية'),
        content: const Text('هيتعطل كل كارت عدّت مدة صلاحيته. الكروت الشغالة مش هتتأثر.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('عطّل')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      final n = await widget.api.disableExpired();
      widget.toast(n == 0 ? 'مفيش كروت منتهية' : 'اتعطل $n كارت');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  // مسح الكروت المنتهية نهائي — بيعدّهم الأول ويعرض العدد في التأكيد
  Future<void> _clearExpired() async {
    int total;
    try {
      total = await widget.api.cardsTotal(status: 'expired');
    } catch (e) {
      widget.toast(e.toString(), error: true);
      return;
    }
    if (!mounted) return;
    if (total == 0) {
      widget.toast('مفيش كروت منتهية');
      return;
    }
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('مسح الكروت المنتهية'),
        content: SizedBox(
          width: dlgW(ctx, 460),
          child: Text(
              'فيه $total كارت منتهي. المسح نهائي ومش هينفع ترجعه.\nالكروت الجديدة والشغالة مش هتتأثر.'),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.red),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('امسح'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    setState(() => _loading = true);
    try {
      final r = await widget.api.deleteExpired();
      widget.toast(r.failed == 0
          ? 'اتمسح ${r.deleted} كارت'
          : 'اتمسح ${r.deleted} كارت، و${r.failed} فشلوا');
      widget.onChanged();
      await _load();
    } catch (e) {
      if (mounted) setState(() => _loading = false);
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _renew(CardItem c) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('تجديد ${c.code}'),
        content: Text(
            'هيتصفّر استهلاك الكارت (${humanBytes(c.usedBytes)}) وتبدأ مدة الصلاحية من دلوقتي، ولو الجهاز متصل هيتقطع ويحتاج يدخل تاني.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('جدّد')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.renewCard(c.code);
      widget.toast('اتجدد ${c.code}');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast('التجديد فشل: $e', error: true);
    }
  }

  int _intOf(dynamic v) => v is num ? v.toInt() : int.tryParse('${v ?? ''}') ?? 0;

  Widget _kv(String k, String v) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 3),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          SizedBox(
              width: 96,
              child: Text(k, style: const TextStyle(fontSize: 12.5, color: Colors.black54))),
          Expanded(child: Text(v, style: const TextStyle(fontSize: 13))),
        ]),
      );

  // شاشة الكارت: الاستهلاك والصلاحية والجلسات، ونفس أزرار الصف
  Future<void> _openCard(CardItem row) async {
    Map<String, dynamic> d;
    try {
      d = await widget.api.cardDetail(row.code);
    } catch (e) {
      widget.toast(e.toString(), error: true);
      return;
    }
    if (!mounted) return;
    final card = (d['card'] is Map)
        ? CardItem.fromJson((d['card'] as Map).cast<String, dynamic>())
        : row;
    final sessions = ((d['sessions'] as List?) ?? [])
        .map((e) => (e as Map).cast<String, dynamic>())
        .toList();
    final act = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(card.code, style: const TextStyle(fontFamily: 'monospace', fontSize: 18)),
        content: SizedBox(
          width: dlgW(ctx, 560),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(children: [
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 2),
                    decoration: BoxDecoration(
                      color: _statusColor(card.status).withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(11),
                    ),
                    child: Text(card.statusAr,
                        style: TextStyle(
                            fontSize: 11.5,
                            fontWeight: FontWeight.bold,
                            color: _statusColor(card.status))),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(card.profileName,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 13, color: Colors.black87)),
                  ),
                ]),
                const Divider(height: 18),
                _kv('المستهلك', '${humanBytes(card.usedBytes)} · ${humanDuration(card.usedSec)}'),
                _kv('المتبقي', card.remainLabel),
                _kv('أول استخدام', humanSince(card.firstUsed)),
                _kv('ينتهي', card.expiresAt > 0 ? humanSince(card.expiresAt) : 'بدون تاريخ'),
                if (card.batch.isNotEmpty) _kv('الدفعة', card.batch),
                if (card.note.isNotEmpty) _kv('ملاحظة', card.note),
                const Divider(height: 18),
                Text('الجلسات (${sessions.length})',
                    style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
                if (sessions.isEmpty)
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: 6),
                    child: Text('مفيش جلسات مسجلة',
                        style: TextStyle(fontSize: 12.5, color: Colors.black45)),
                  )
                else
                  for (final s in sessions.take(10))
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Row(children: [
                          Expanded(
                            child: Text('${s['mac'] ?? ''}',
                                style:
                                    const TextStyle(fontFamily: 'monospace', fontSize: 12.5)),
                          ),
                          Text(s['active'] == true ? 'شغالة' : 'خلصت',
                              style: TextStyle(
                                  fontSize: 12,
                                  color: s['active'] == true
                                      ? const Color(0xFF177A45)
                                      : Colors.black45)),
                        ]),
                        Text(
                            'من ${humanSince(_intOf(s['start']))}'
                            '${_intOf(s['ended']) > 0 ? ' · لـ ${humanSince(_intOf(s['ended']))}' : ''}'
                            ' · استهلاك ${humanBytes(_intOf(s['last_bytes']))}',
                            style: const TextStyle(fontSize: 12, color: Colors.black54)),
                      ]),
                    ),
                if (sessions.length > 10)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Text('و${sessions.length - 10} جلسة أقدم',
                        style: const TextStyle(fontSize: 12, color: Colors.black45)),
                  ),
              ],
            ),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, 'close'), child: const Text('إغلاق')),
          TextButton(onPressed: () => Navigator.pop(ctx, 'renew'), child: const Text('تجديد')),
          TextButton(
              onPressed: () => Navigator.pop(ctx, 'toggle'),
              child: Text(card.status == 'disabled' ? 'تفعيل' : 'تعطيل')),
          TextButton(
              style: TextButton.styleFrom(foregroundColor: Colors.red.shade700),
              onPressed: () => Navigator.pop(ctx, 'delete'),
              child: const Text('حذف')),
        ],
      ),
    );
    if (!mounted) return;
    if (act == 'renew') await _renew(card);
    if (act == 'toggle') await _toggle(card);
    if (act == 'delete') await _delete(card);
  }

  Future<void> _toggle(CardItem c) async {
    try {
      final disable = c.status != 'disabled';
      await widget.api.setCardDisabled(c.code, disable);
      widget.toast(disable ? 'تم تعطيل ${c.code}' : 'تم تفعيل ${c.code}');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _delete(CardItem c) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('حذف كارت'),
        content: Text('تحذف الكارت ${c.code} خالص؟ اللي اتباع مش هيتعوض.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.red.shade700),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('احذف'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.deleteCard(c.code);
      widget.toast('اتحذف ${c.code}');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Color _statusColor(String s) {
    switch (s) {
      case 'active':
        return const Color(0xFF177A45);
      case 'used':
        return const Color(0xFF96601A);
      case 'expired':
        return const Color(0xFF96601A);
      case 'disabled':
        return const Color(0xFFA12B21);
      default:
        return const Color(0xFF54697D);
    }
  }

  // تصدير الكروت اللي في الفلتر الحالي لملف CSV يفتح في Excel
  Future<void> _export() async {
    try {
      final bytes = await widget.api.cardsCsv(q: _q.text.trim(), status: _status);
      final dir = (Platform.isAndroid || Platform.isIOS)
          ? AppPaths.dir
          : (Platform.environment['USERPROFILE'] ?? Directory.current.path);
      final now = DateTime.now();
      final day = '${now.year}-${now.month.toString().padLeft(2, '0')}-'
          '${now.day.toString().padLeft(2, '0')}';
      final path = '$dir${Platform.pathSeparator}hotspot-cards-$day.csv';
      await File(path).writeAsBytes(bytes);
      widget.toast('الكروت اتحفظت: $path');
    } catch (e) {
      widget.toast('التصدير فشل: $e', error: true);
    }
  }

  /// استيراد كروت قديمة: تلصق الأكواد وتختار الباقة، والسيرفر بيضيف الناقص بس
  /// (المكرر بيترجع في skipped). الصلاحية بتبدأ من أول دخول، مش من الاستيراد.
  Future<void> _import() async {
    List<ProfileEntry> profiles;
    try {
      profiles = await widget.api.profiles();
    } catch (e) {
      widget.toast(e.toString(), error: true);
      return;
    }
    if (!mounted) return;
    if (profiles.isEmpty) {
      widget.toast('اعمل بروفايل الأول عشان الكروت تاخد سرعتها وحدودها', error: true);
      return;
    }
    final codes = TextEditingController();
    final note = TextEditingController(text: 'كروت قديمة');
    var profileId = profiles.first.profile.id;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setLocal) => AlertDialog(
          title: const Text('استيراد كروت قديمة'),
          content: SizedBox(
            width: dlgW(ctx, 540),
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              DropdownButtonFormField<String>(
                value: profileId,
                decoration: _dec(isNarrow(ctx)
                    ? 'الباقة'
                    : 'الباقة اللي الكروت هتشتغل عليها'),
                items: profiles
                    .map((e) => DropdownMenuItem(
                          value: e.profile.id,
                          child: Text('${e.profile.name} — ${e.profile.speedLabel}'),
                        ))
                    .toList(),
                onChanged: (v) {
                  if (v != null) setLocal(() => profileId = v);
                },
              ),
              const SizedBox(height: 10),
              TextField(controller: note, decoration: _dec('ملاحظة')),
              const SizedBox(height: 10),
              TextField(
                controller: codes,
                maxLines: 8,
                decoration: _dec('الأكواد — كل كود في سطر أو بينهم فاصلة',
                    hint: '12345678\n87654321'),
              ),
              const SizedBox(height: 8),
              const Text(
                'الاستيراد بيضيف على الكروت اللي موجودة، مش بيستبدلها. '
                'الصلاحية بتبدأ من أول دخول للكارت، والاستهلاك القديم مش بينتقل. '
                'لو عندك أكواد لباقات مختلفة، اعملهم استيراد لكل باقة لوحدها.',
                style: TextStyle(fontSize: 11.5, color: Colors.black45),
              ),
            ]),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('استورد')),
          ],
        ),
      ),
    );
    if (ok != true || !mounted) return;
    final list = parseCodeList(codes.text);
    if (list.isEmpty) {
      widget.toast('مفيش أكواد في الخانة', error: true);
      return;
    }
    setState(() => _loading = true);
    try {
      final r = await widget.api.importCards(
          profileId: profileId, codes: list, note: note.text.trim());
      final added = (r['added_count'] as num?)?.toInt() ??
          ((r['added'] as List?)?.length ?? 0);
      final updated = (r['updated_count'] as num?)?.toInt() ??
          ((r['updated'] as List?)?.length ?? 0);
      final skipped = (r['skipped'] as List?)?.length ?? 0;
      widget.toast([
        'اتضاف $added كارت',
        if (updated > 0) 'اتحدّث $updated',
        if (skipped > 0) '$skipped كان موجود',
      ].join(' · '));
      widget.onChanged();
      await _load();
    } catch (e) {
      if (mounted) setState(() => _loading = false);
      widget.toast(e.toString(), error: true);
    }
  }

  /// شاشة الموبايل: كل حاجة بعرض الشاشة، والكروت صفوف مش أعمدة
  Widget _narrow(BuildContext context) {
    const filters = {'all': 'الكل', 'new': 'جديد', 'active': 'نشط', 'used': 'خلص', 'disabled': 'معطل'};
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          TextField(
            controller: _q,
            decoration: _dec('ابحث بالكود أو الدفعة', suffix: const Icon(Icons.search, size: 18)),
            textInputAction: TextInputAction.search,
            onSubmitted: (_) => _load(),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              for (final e in filters.entries)
                ChoiceChip(
                  label: Text(e.value, style: const TextStyle(fontSize: 12)),
                  selected: _status == e.key,
                  onSelected: (_) {
                    setState(() {
                      _status = e.key;
                      _offset = 0;
                    });
                    _load();
                  },
                ),
            ],
          ),
          const SizedBox(height: 8),
          Row(children: [
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _import,
                icon: const Icon(Icons.playlist_add, size: 16),
                label: const Text('استيراد', style: TextStyle(fontSize: 12.5)),
              ),
            ),
            const SizedBox(width: 6),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _export,
                icon: const Icon(Icons.grid_on, size: 16),
                label: const Text('تصدير', style: TextStyle(fontSize: 12.5)),
              ),
            ),
          ]),
          const SizedBox(height: 6),
          Row(children: [
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _disableExpired,
                icon: const Icon(Icons.auto_delete_outlined, size: 16),
                label: const Text('عطّل المنتهية', style: TextStyle(fontSize: 12.5)),
              ),
            ),
            const SizedBox(width: 6),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _clearExpired,
                icon: const Icon(Icons.delete_sweep_outlined, size: 16),
                style: OutlinedButton.styleFrom(foregroundColor: Colors.red.shade700),
                label: const Text('امسح المنتهية', style: TextStyle(fontSize: 12.5)),
              ),
            ),
          ]),
          const SizedBox(height: 4),
          Row(children: [
            Expanded(child: _countLine()),
            _pager(),
          ]),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 12.5)),
            ),
          const SizedBox(height: 4),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _cards.isEmpty
                    ? const Center(
                        child: Text('مفيش كروت بالبحث ده',
                            style: TextStyle(color: Colors.black45, fontSize: 15)))
                    : RefreshIndicator(
                        onRefresh: _load,
                        child: ListView.separated(
                          padding: const EdgeInsets.only(bottom: 14),
                          physics: const AlwaysScrollableScrollPhysics(),
                          itemCount: _cards.length,
                          separatorBuilder: (_, __) => const SizedBox(height: 8),
                          itemBuilder: (ctx, i) => InkWell(
                            onTap: () => _openCard(_cards[i]),
                            child: _narrowCard(_cards[i]),
                          ),
                        ),
                      ),
          ),
        ],
      ),
    );
  }

  Widget _narrowCard(CardItem c) {
    return Card(
      elevation: 0,
      shape: RoundedRectangleBorder(
        side: const BorderSide(color: Color(0xFFDDE5EE)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(children: [
              Expanded(
                child: Text(c.code,
                    style: const TextStyle(
                        fontFamily: 'monospace', fontWeight: FontWeight.bold, fontSize: 16)),
              ),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                decoration: BoxDecoration(
                  color: _statusColor(c.status).withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Text(c.statusAr,
                    style: TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.bold,
                        color: _statusColor(c.status))),
              ),
            ]),
            const SizedBox(height: 4),
            Text('${c.profileName}${c.batch.isEmpty ? '' : ' · ${c.batch}'}',
                style: const TextStyle(fontSize: 12.5, color: Colors.black54)),
            const SizedBox(height: 2),
            Text('استهلاك ${humanBytes(c.usedBytes)} · ${humanDuration(c.usedSec)} · باقي ${c.remainLabel}',
                style: const TextStyle(fontSize: 12, color: Colors.black87)),
            if (c.note.isNotEmpty) ...[
              const SizedBox(height: 2),
              Text(c.note, style: const TextStyle(fontSize: 11.5, color: Colors.black45)),
            ],
            Row(children: [
              TextButton(
                  onPressed: () => _renew(c),
                  child: const Text('تجديد', style: TextStyle(fontSize: 12.5))),
              TextButton(
                  onPressed: () => _toggle(c),
                  child: Text(c.status == 'disabled' ? 'تفعيل' : 'تعطيل',
                      style: const TextStyle(fontSize: 12.5))),
              const Spacer(),
              IconButton(
                tooltip: 'حذف',
                onPressed: () => _delete(c),
                icon: const Icon(Icons.delete_outline, size: 18),
              ),
            ]),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final filters = {'all': 'الكل', 'new': 'جديد', 'active': 'نشط', 'used': 'خلص', 'disabled': 'معطل'};
    if (isNarrow(context)) return _narrow(context);
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // الشريط واسع؛ لو الشباك ضاق بنمرّره أفقي بدل شرايط الـ overflow
          LayoutBuilder(builder: (ctx, cons) => SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: SizedBox(
              width: cons.maxWidth < 1240 ? 1240 : cons.maxWidth,
              child: Row(children: [
            SizedBox(
              width: 260,
              child: TextField(
                controller: _q,
                decoration: _dec('ابحث بالكود أو الدفعة',
                    suffix: const Icon(Icons.search, size: 18)),
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _load(),
              ),
            ),
            const SizedBox(width: 10),
            for (final e in filters.entries) ...[
              ChoiceChip(
                label: Text(e.value, style: const TextStyle(fontSize: 12.5)),
                selected: _status == e.key,
                onSelected: (_) {
                  setState(() {
                    _status = e.key;
                    _offset = 0;
                  });
                  _load();
                },
              ),
              const SizedBox(width: 6),
            ],
            const Spacer(),
            _countLine(),
            const SizedBox(width: 10),
            OutlinedButton.icon(
              onPressed: _disableExpired,
              icon: const Icon(Icons.auto_delete_outlined, size: 16),
              label: const Text('عطّل المنتهية', style: TextStyle(fontSize: 12.5)),
            ),
            const SizedBox(width: 10),
            OutlinedButton.icon(
              onPressed: _clearExpired,
              icon: const Icon(Icons.delete_sweep_outlined, size: 16),
              style: OutlinedButton.styleFrom(foregroundColor: Colors.red.shade700),
              label: const Text('امسح المنتهية', style: TextStyle(fontSize: 12.5)),
            ),
            const SizedBox(width: 10),
            OutlinedButton.icon(
              onPressed: _import,
              icon: const Icon(Icons.playlist_add, size: 16),
              label: const Text('استيراد كروت', style: TextStyle(fontSize: 12.5)),
            ),
            const SizedBox(width: 10),
            OutlinedButton.icon(
              onPressed: _export,
              icon: const Icon(Icons.grid_on, size: 16),
              label: const Text('تصدير CSV', style: TextStyle(fontSize: 12.5)),
            ),
            const SizedBox(width: 10),
            _pager(),
          ]),
          ))),
          const SizedBox(height: 10),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 13)),
            ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : _cards.isEmpty
                    ? const Center(
                        child: Text('مفيش كروت بالبحث ده',
                            style: TextStyle(color: Colors.black45, fontSize: 15)))
                    : Card(
                        elevation: 0,
                        shape: RoundedRectangleBorder(
                          side: const BorderSide(color: Color(0xFFDDE5EE)),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Column(children: [
                          Container(
                            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
                            decoration: const BoxDecoration(
                              color: Color(0xFFF2F6FA),
                              borderRadius: BorderRadius.vertical(top: Radius.circular(10)),
                            ),
                            child: const Row(children: [
                              SizedBox(width: 120, child: Text('الكود', style: _th)),
                              SizedBox(width: 150, child: Text('البروفايل', style: _th)),
                              SizedBox(width: 80, child: Text('الحالة', style: _th)),
                              SizedBox(width: 110, child: Text('أول استخدام', style: _th)),
                              SizedBox(width: 110, child: Text('الوقت', style: _th)),
                              SizedBox(width: 110, child: Text('البيانات', style: _th)),
                              SizedBox(width: 110, child: Text('المتبقي', style: _th)),
                              Expanded(child: Text('ملاحظة', style: _th)),
                            ]),
                          ),
                          Expanded(
                            child: RefreshIndicator(
                              onRefresh: _load,
                              child: ListView.separated(
                              physics: const AlwaysScrollableScrollPhysics(),
                              itemCount: _cards.length,
                              separatorBuilder: (_, __) =>
                                  const Divider(height: 1, color: Color(0xFFEEF2F6)),
                              itemBuilder: (ctx, i) {
                                final c = _cards[i];
                                return InkWell(
                                  onTap: () => _openCard(c),
                                  child: Padding(
                                  padding:
                                      const EdgeInsets.symmetric(horizontal: 14, vertical: 7),
                                  child: Row(children: [
                                    SizedBox(
                                      width: 120,
                                      child: Text(c.code,
                                          style: const TextStyle(
                                              fontFamily: 'monospace',
                                              fontWeight: FontWeight.bold,
                                              fontSize: 14)),
                                    ),
                                    SizedBox(
                                        width: 150,
                                        child: Text(c.profileName,
                                            style: const TextStyle(fontSize: 12.5))),
                                    SizedBox(
                                      width: 80,
                                      child: Container(
                                        alignment: Alignment.centerRight,
                                        child: Container(
                                          padding: const EdgeInsets.symmetric(
                                              horizontal: 9, vertical: 2),
                                          decoration: BoxDecoration(
                                            color: _statusColor(c.status).withValues(alpha: 0.12),
                                            borderRadius: BorderRadius.circular(11),
                                          ),
                                          child: Text(c.statusAr,
                                              style: TextStyle(
                                                  fontSize: 11.5,
                                                  fontWeight: FontWeight.bold,
                                                  color: _statusColor(c.status))),
                                        ),
                                      ),
                                    ),
                                    SizedBox(
                                        width: 110,
                                        child: Text(humanSince(c.firstUsed),
                                            style: const TextStyle(
                                                fontSize: 12, color: Colors.black54))),
                                    SizedBox(
                                        width: 110,
                                        child: Text(humanDuration(c.usedSec),
                                            style: const TextStyle(
                                                fontFamily: 'monospace', fontSize: 12.5))),
                                    SizedBox(
                                        width: 110,
                                        child: Text(humanBytes(c.usedBytes),
                                            style: const TextStyle(
                                                fontFamily: 'monospace', fontSize: 12.5))),
                                    SizedBox(
                                        width: 110,
                                        child: Text(c.remainLabel,
                                            style: const TextStyle(
                                                fontFamily: 'monospace', fontSize: 12.5)),
                                      ),
                                    Expanded(
                                      child: Text(c.note.isEmpty ? c.batch : c.note,
                                          overflow: TextOverflow.ellipsis,
                                          style: const TextStyle(
                                              fontSize: 12, color: Colors.black45)),
                                    ),
                                    TextButton(
                                      onPressed: () => _renew(c),
                                      child: const Text('تجديد',
                                          style: TextStyle(fontSize: 12.5)),
                                    ),
                                    TextButton(
                                      onPressed: () => _toggle(c),
                                      child: Text(c.status == 'disabled' ? 'تفعيل' : 'تعطيل',
                                          style: const TextStyle(fontSize: 12.5)),
                                    ),
                                    IconButton(
                                      tooltip: 'حذف',
                                      onPressed: () => _delete(c),
                                      icon: const Icon(Icons.delete_outline, size: 18),
                                    ),
                                  ]),
                                ));
                              },
                            ),
                            ),
                          ),
                        ]),
                      ),
          ),
        ],
      ),
    );
  }
}

const _th = TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: Color(0xFF40556B));

// ---------------------------------------------------------------- PROFILES

class ProfilesScreen extends StatefulWidget {
  final Api api;
  final void Function(String, {bool error}) toast;
  final VoidCallback onChanged;
  const ProfilesScreen({super.key, required this.api, required this.toast, required this.onChanged});
  @override
  State<ProfilesScreen> createState() => _ProfilesScreenState();
}

class _ProfilesScreenState extends State<ProfilesScreen> {
  List<ProfileEntry> _items = [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final items = await widget.api.profiles();
      if (!mounted) return;
      setState(() {
        _items = items;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  Future<void> _edit(Profile? p) async {
    final res = await showDialog<Profile>(
      context: context,
      builder: (ctx) => ProfileDialog(profile: p),
    );
    if (res == null) return;
    try {
      await widget.api.saveProfile(res);
      widget.toast('تم حفظ البروفايل');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _delete(Profile p) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('حذف بروفايل'),
        content: Text('تحذف «${p.name}»؟'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.red.shade700),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('احذف'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.deleteProfile(p.id);
      widget.toast('اتحذف');
      widget.onChanged();
      await _load();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Widget _fact(String k, String v) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
        decoration: BoxDecoration(
          color: const Color(0xFFF2F6FA),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text('$k: $v', style: const TextStyle(fontSize: 11.5, color: kDark)),
      );

  Widget _narrow(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(
            width: double.infinity,
            child: FilledButton.icon(
              onPressed: () => _edit(null),
              icon: const Icon(Icons.add, size: 18),
              label: const Text('إضافة بروفايل'),
            ),
          ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 12.5)),
            ),
          const SizedBox(height: 8),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : ListView.separated(
                    padding: const EdgeInsets.only(bottom: 14),
                    itemCount: _items.length,
                    separatorBuilder: (_, __) => const SizedBox(height: 8),
                    itemBuilder: (ctx, i) => _narrowProfile(_items[i]),
                  ),
          ),
        ],
      ),
    );
  }

  Widget _narrowProfile(ProfileEntry e) {
    final p = e.profile;
    return Card(
      elevation: 0,
      shape: RoundedRectangleBorder(
        side: const BorderSide(color: Color(0xFFDDE5EE)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(p.name,
                style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15)),
            const SizedBox(height: 6),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                _fact('سرعة', p.speedLabel),
                _fact('جلسة',
                    p.sessionMin > 0 ? '${minToDaysText(p.sessionMin)} يوم' : 'مفتوح'),
                _fact('وقت', p.uptimeMin > 0 ? '${minToDaysText(p.uptimeMin)} يوم' : 'مفتوح'),
                _fact('بيانات', p.dataMb > 0 ? '${p.dataMb} ميجا' : 'مفتوح'),
                _fact('صلاحية', p.validityDays > 0 ? '${p.validityDays} يوم' : 'بدون'),
                _fact('أجهزة', '${p.sharedUsers}'),
              ],
            ),
            Row(children: [
              TextButton(
                  onPressed: () => _edit(p),
                  child: const Text('تعديل', style: TextStyle(fontSize: 12.5))),
              const Spacer(),
              TextButton(
                  onPressed: () => _delete(p),
                  style: TextButton.styleFrom(foregroundColor: Colors.red.shade700),
                  child: const Text('احذف', style: TextStyle(fontSize: 12.5))),
            ]),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (isNarrow(context)) return _narrow(context);
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(children: [
            FilledButton.icon(
              onPressed: () => _edit(null),
              icon: const Icon(Icons.add, size: 18),
              label: const Text('إضافة بروفايل'),
            ),
            const SizedBox(width: 12),
            const Expanded(
              child: Text(
                'البروفايل = السرعة + الوقت + الجيجات + الصلاحية. أي كارت بياخد بروفايل.',
                style: TextStyle(fontSize: 12.5, color: Colors.black54),
              ),
            ),
          ]),
          const SizedBox(height: 10),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 13)),
            ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : ListView.separated(
                    itemCount: _items.length,
                    separatorBuilder: (_, __) => const SizedBox(height: 8),
                    itemBuilder: (ctx, i) {
                      final e = _items[i];
                      final p = e.profile;
                      return Card(
                        elevation: 0,
                        shape: RoundedRectangleBorder(
                          side: const BorderSide(color: Color(0xFFDDE5EE)),
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                          child: Row(children: [
                            SizedBox(
                              width: 170,
                              child: Text(p.name,
                                  style: const TextStyle(
                                      fontWeight: FontWeight.bold, fontSize: 14.5)),
                            ),
                            _cell('تحميل/رفع', p.speedLabel, 130),
                            _cell('مدة الجلسة',
                                p.sessionMin > 0 ? '${minToDaysText(p.sessionMin)} يوم' : 'مفتوح',
                                110),
                            _cell('حد الوقت',
                                p.uptimeMin > 0 ? '${minToDaysText(p.uptimeMin)} يوم' : 'مفتوح',
                                110),
                            _cell('حد البيانات',
                                p.dataMb > 0 ? '${p.dataMb} ميجا' : 'مفتوح', 110),
                            _cell('الصلاحية',
                                p.validityDays > 0 ? '${p.validityDays} يوم' : 'بدون', 100),
                            _cell('أجهزة', '${p.sharedUsers}', 70),
                            _cell('كروت', '${e.cards}', 70),
                            const Spacer(),
                            TextButton(
                              onPressed: () => _edit(p),
                              child: const Text('تعديل', style: TextStyle(fontSize: 12.5)),
                            ),
                            IconButton(
                              tooltip: 'حذف',
                              onPressed: () => _delete(p),
                              icon: const Icon(Icons.delete_outline, size: 18),
                            ),
                          ]),
                        ),
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }

  Widget _cell(String label, String value, double w) => SizedBox(
        width: w,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: const TextStyle(fontSize: 10.5, color: Colors.black45)),
            const SizedBox(height: 2),
            Text(value, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
          ],
        ),
      );
}

class ProfileDialog extends StatefulWidget {
  final Profile? profile;
  const ProfileDialog({super.key, this.profile});
  @override
  State<ProfileDialog> createState() => _ProfileDialogState();
}

class _ProfileDialogState extends State<ProfileDialog> {
  late final TextEditingController _name;
  late final TextEditingController _down;
  late final TextEditingController _up;
  late final TextEditingController _session;
  late final TextEditingController _uptime;
  late final TextEditingController _data;
  late final TextEditingController _validity;
  late final TextEditingController _shared;
  late final TextEditingController _price;
  String? _err;

  // بنسجّل النص الأصلي لحقول التحويل (ميجا/يوم) عشان لو المستخدم ماغيّرهوش
  // نرجّع القيمة الخام زي ما هي، بدل ما نعيد حسابها من نص متقرّب (toStringAsFixed)
  // ونفقد دقة قيمة مش مضبوطة على يوم/ميجا بالظبط (مثلاً sessionMin=90).
  String _initDown = '';
  String _initUp = '';
  String _initSession = '';
  String _initUptime = '';

  @override
  void initState() {
    super.initState();
    final p = widget.profile;
    _name = TextEditingController(text: p?.name ?? '');
    _down = TextEditingController(text: p == null ? '10' : kbpsToMbpsText(p.downKbps));
    _up = TextEditingController(text: p == null ? '4' : kbpsToMbpsText(p.upKbps));
    _session = TextEditingController(text: p == null ? '1' : minToDaysText(p.sessionMin));
    _uptime = TextEditingController(text: p == null ? '1' : minToDaysText(p.uptimeMin));
    _data = TextEditingController(text: p == null ? '1024' : '${p.dataMb}');
    _validity = TextEditingController(text: p == null ? '1' : '${p.validityDays}');
    _shared = TextEditingController(text: p == null ? '1' : '${p.sharedUsers}');
    _price = TextEditingController(text: p == null ? '0' : '${p.price}');
    _initDown = _down.text;
    _initUp = _up.text;
    _initSession = _session.text;
    _initUptime = _uptime.text;
  }

  @override
  void dispose() {
    for (final c in [_name, _down, _up, _session, _uptime, _data, _validity, _shared, _price]) {
      c.dispose();
    }
    super.dispose();
  }

  int _n(TextEditingController c) => int.tryParse(c.text.trim()) ?? 0;

  // السرعة بتتكتب بالميجا، والسقف 100 ميجا للعميل الواحد
  static const double maxClientMbps = 100;

  double _mbps(TextEditingController c) =>
      double.tryParse(c.text.trim().replaceAll(',', '.')) ?? 0;

  // بترجع رسالة خطأ لو النص مش رقم صحيح مقبول (فاضي = 0 مقبول)، وإلا null.
  String? _badInt(TextEditingController c, String label) {
    final t = c.text.trim();
    if (t.isEmpty) return null;
    final v = int.tryParse(t);
    if (v == null) return '$label: اكتب رقم صحيح';
    if (v < 0) return '$label: مش ممكن يكون بالسالب';
    return null;
  }

  void _save() {
    if (_name.text.trim().isEmpty) {
      setState(() => _err = 'اسم البروفايل مطلوب');
      return;
    }
    if (_mbps(_down) > maxClientMbps || _mbps(_up) > maxClientMbps) {
      setState(() => _err = 'أقصى سرعة للعميل 100 ميجا. اكتب 10 لميجا 10 مثلًا.');
      return;
    }
    if (_mbps(_down) < 0 || _mbps(_up) < 0) {
      setState(() => _err = 'السرعة مش ممكن تكون بالسالب');
      return;
    }
    for (final f in [
      (_data, 'حد البيانات'),
      (_validity, 'الصلاحية'),
      (_shared, 'عدد الأجهزة'),
    ]) {
      final err = _badInt(f.$1, f.$2);
      if (err != null) {
        setState(() => _err = err);
        return;
      }
    }
    final orig = widget.profile;
    final p = Profile(
      id: orig?.id ?? '',
      name: _name.text.trim(),
      downKbps: (orig != null && _down.text == _initDown) ? orig.downKbps : mbpsToKbps(_down.text),
      upKbps: (orig != null && _up.text == _initUp) ? orig.upKbps : mbpsToKbps(_up.text),
      sessionMin:
          (orig != null && _session.text == _initSession) ? orig.sessionMin : daysToMin(_session.text),
      uptimeMin:
          (orig != null && _uptime.text == _initUptime) ? orig.uptimeMin : daysToMin(_uptime.text),
      dataMb: _n(_data),
      validityDays: _n(_validity),
      sharedUsers: _n(_shared) <= 0 ? 1 : _n(_shared),
      price: double.tryParse(_price.text.trim()) ?? 0,
    );
    Navigator.pop(context, p);
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.profile == null ? 'بروفايل جديد' : 'تعديل بروفايل'),
      content: SizedBox(
        width: dlgW(context, 520),
        child: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(
              controller: _name,
              autofocus: true,
              decoration: _dec('اسم البروفايل', hint: 'مثال: 2 جيجا / أسبوع'),
              textInputAction: TextInputAction.next,
            ),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                  child: TextField(
                      controller: _down,
                      keyboardType: TextInputType.number,
                      decoration: _dec('سرعة التحميل (ميجا)'),
                      textInputAction: TextInputAction.next)),
              const SizedBox(width: 10),
              Expanded(
                  child: TextField(
                      controller: _up,
                      keyboardType: TextInputType.number,
                      decoration: _dec('سرعة الرفع (ميجا)'),
                      textInputAction: TextInputAction.next)),
            ]),
            Padding(
              padding: const EdgeInsets.only(top: 6, bottom: 2),
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: Text(
                  'السرعة بالميجا: 10 = 10 ميجا · أقصى حاجة 100 ميجا للعميل الواحد',
                  style: TextStyle(fontSize: 12, color: Colors.blueGrey.shade600),
                ),
              ),
            ),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                  child: TextField(
                      controller: _session,
                      keyboardType: TextInputType.number,
                      decoration: _dec('مدة الجلسة (يوم)'),
                      textInputAction: TextInputAction.next)),
              const SizedBox(width: 10),
              Expanded(
                  child: TextField(
                      controller: _uptime,
                      keyboardType: TextInputType.number,
                      decoration: _dec('حد الوقت الكلي (يوم)'),
                      textInputAction: TextInputAction.next)),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                  child: TextField(
                      controller: _data,
                      keyboardType: TextInputType.number,
                      decoration: _dec('حد البيانات (ميجا)'),
                      textInputAction: TextInputAction.next)),
              const SizedBox(width: 10),
              Expanded(
                  child: TextField(
                      controller: _validity,
                      keyboardType: TextInputType.number,
                      decoration: _dec('الصلاحية من أول استخدام (يوم)'),
                      textInputAction: TextInputAction.next)),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                  child: TextField(
                      controller: _shared,
                      keyboardType: TextInputType.number,
                      decoration: _dec('عدد الأجهزة في نفس الوقت (أقل حاجة 1)'),
                      textInputAction: TextInputAction.next)),
              const SizedBox(width: 10),
              Expanded(
                  child: TextField(
                      controller: _price,
                      keyboardType: TextInputType.number,
                      decoration: _dec('السعر (جنيه، اختياري)'),
                      textInputAction: TextInputAction.done,
                      onSubmitted: (_) => _save())),
            ]),
            const SizedBox(height: 8),
            const Align(
              alignment: Alignment.centerRight,
              child: Text('أي حد تانٍ تسيبه 0 = بدون حد · اليوم = 24 ساعة',
                  style: TextStyle(fontSize: 11.5, color: Colors.black45)),
            ),
            if (_err != null)
              Align(
                alignment: Alignment.centerRight,
                child: Text(_err!, style: const TextStyle(color: Colors.red, fontSize: 12.5)),
              ),
          ]),
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('إلغاء')),
        FilledButton(onPressed: _save, child: const Text('حفظ')),
      ],
    );
  }
}

// ---------------------------------------------------------------- VOUCHERS

class VouchersScreen extends StatefulWidget {
  final Api api;
  final void Function(String, {bool error}) toast;
  final VoidCallback onChanged;
  const VouchersScreen({super.key, required this.api, required this.toast, required this.onChanged});
  @override
  State<VouchersScreen> createState() => _VouchersScreenState();
}

class _VouchersScreenState extends State<VouchersScreen> {
  final TextEditingController _count = TextEditingController(text: '40');
  final TextEditingController _batch = TextEditingController();
  final TextEditingController _note = TextEditingController();
  List<ProfileEntry> _profiles = [];
  String? _profileId;
  bool _busy = false;
  bool _print = true;
  List<String> _lastCodes = [];
  String _lastBatch = '';
  String? _lastFile;
  int _template = 3;
  bool _qr = true;
  HotspotSettings _saved = const HotspotSettings();

  @override
  void initState() {
    super.initState();
    _loadProfiles();
  }

  Future<void> _loadProfiles() async {
    try {
      final p = await widget.api.profiles();
      final st = await widget.api.getSettings();
      if (!mounted) return;
      setState(() {
        _profiles = p;
        _saved = st;
        _template = st.cardTemplate;
        // لو البروفايل المختار اتحذف (أو أول تحميل)، رجّع الاختيار لأول بروفايل متاح
        // بدل ما يفضل مؤشر على بروفايل مش موجود (كان بيكسر الـ DropdownButton).
        final stillExists = _profileId != null && p.any((e) => e.profile.id == _profileId);
        if (!stillExists) {
          _profileId = p.isNotEmpty ? p.first.profile.id : null;
        }
      });
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _setTemplate(int t) async {
    setState(() => _template = t);
    final next = HotspotSettings(
      netName: _saved.netName,
      phone: _saved.phone,
      note: _saved.note,
      cardTemplate: t,
      execDisabled: _saved.execDisabled,
    );
    try {
      await widget.api.saveSettings(next);
      if (mounted) setState(() => _saved = next);
    } catch (e) {
      widget.toast('مش قادر أحفظ الشكل: $e', error: true);
    }
  }

  String get _sizeLabel {
    final p = _selected;
    if (p == null) return '';
    if (p.dataMb <= 0) return 'بدون حد';
    final gb = p.dataMb / 1024;
    return '${gb == gb.roundToDouble() ? gb.toStringAsFixed(0) : gb.toStringAsFixed(1)} جيجا';
  }

  String get _priceLabel {
    final p = _selected;
    if (p == null || p.price <= 0) return '';
    final v = p.price;
    return '${v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(1)} جنيه';
  }

  Profile? get _selected {
    for (final e in _profiles) {
      if (e.profile.id == _profileId) return e.profile;
    }
    return _profiles.isEmpty ? null : _profiles.first.profile;
  }

  /// عنوان الراوتر اللي في إعدادات التطبيق — منه بنبني رابط الـQR
  /// (http://<العنوان>:2080/c/<الكود>، بورت البوابة: openNDS مابيحوّلش عنوان الراوتر).
  String? get _qrHost {
    try {
      var b = widget.api.base.trim();
      if (b.isEmpty) return null;
      if (!b.startsWith('http://') && !b.startsWith('https://')) b = 'http://$b';
      final h = Uri.parse(b).host;
      return h.isEmpty ? null : h;
    } catch (_) {
      return null;
    }
  }

  Future<pw.Font> _arabicFont() async {
    final data = await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf');
    return pw.Font.ttf(data);
  }

  Future<void> _generate() async {
    final p = _selected;
    if (p == null) {
      widget.toast('اعمل بروفايل الأول', error: true);
      return;
    }
    final count = int.tryParse(_count.text.trim()) ?? 0;
    if (count <= 0) {
      widget.toast('اكتب عدد صحيح', error: true);
      return;
    }
    setState(() => _busy = true);
    try {
      final codes = await widget.api.generateCards(
        profileId: p.id,
        count: count,
        batch: _batch.text.trim(),
        note: _note.text.trim(),
      );
      if (!mounted) return;
      setState(() {
        _lastCodes = codes;
        _lastBatch = _batch.text.trim();
        _lastFile = null;
      });
      widget.onChanged();
      widget.toast('اتولد ${codes.length} كارت');
      if (_print) await _savePdf();
    } catch (e) {
      widget.toast(e.toString(), error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _saveDir() {
    if (Platform.isAndroid || Platform.isIOS) return AppPaths.dir;
    final home = Platform.environment['USERPROFILE'] ?? Platform.environment['HOME'] ?? '';
    if (home.isNotEmpty) {
      final docs = Directory('$home${Platform.pathSeparator}Documents');
      if (docs.existsSync()) return docs.path;
    }
    return File(Platform.resolvedExecutable).parent.path;
  }

  Future<void> _savePdf() async {
    if (_lastCodes.isEmpty) return;
    setState(() => _busy = true);
    try {
      final bytes = await buildCardsPdf(
        codes: _lastCodes,
        arabic: await _arabicFont(),
        sizeLabel: _sizeLabel,
        priceLabel: _priceLabel,
        template: _template,
        portalHost: _qrHost,
        showQr: _qr,
      );
      final stamp = DateTime.now().millisecondsSinceEpoch;
      final path = '${_saveDir()}${Platform.pathSeparator}cards-$stamp.pdf';
      await File(path).writeAsBytes(bytes, flush: true);
      if (!mounted) return;
      setState(() => _lastFile = path);
      widget.toast('الملف اتحفظ: $path');
    } catch (e) {
      widget.toast('مشكلة في PDF: $e', error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// إعادة طبع دفعة قديمة: قائمة بالدفعات اللي اتولدت قبل كده، تختار منها بدل
  /// ما تكتب الاسم بالحرف (الاسم عربي وفيه مسافات، وأي غلطة كانت بتطلع
  /// «مفيش كروت بالاسم ده»). لو مفيش دفعات مسجلة (كروت مستوردة مثلاً) بنرجع
  /// للكتابة اليدوية زي الأول.
  Future<void> _reprint() async {
    List<BatchInfo> all;
    setState(() => _busy = true);
    try {
      all = await widget.api.batches();
    } catch (e) {
      if (mounted) setState(() => _busy = false);
      widget.toast(e.toString(), error: true);
      return;
    }
    if (mounted) setState(() => _busy = false);
    if (!mounted) return;
    final batches = all.where((b) => b.batch.trim().isNotEmpty).toList();
    String? name;
    if (batches.isNotEmpty) {
      name = await showDialog<String>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('إعادة طبع دفعة'),
          content: SizedBox(
            width: dlgW(ctx, 470),
            height: 380,
            child: ListView.separated(
              itemCount: batches.length,
              separatorBuilder: (_, __) => const Divider(height: 1),
              itemBuilder: (c, i) {
                final b = batches[i];
                return ListTile(
                  dense: true,
                  title: Text(b.label,
                      style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
                  subtitle: Text(
                    '${b.count} كارت · ${b.profileName} · جديد ${b.newCount}',
                    style: const TextStyle(fontSize: 12),
                  ),
                  trailing: const Icon(Icons.print_outlined, size: 18),
                  onTap: () => Navigator.pop(ctx, b.batch),
                );
              },
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('إلغاء')),
          ],
        ),
      );
    } else {
      name = await _askBatchName();
    }
    if (name == null || name.trim().isEmpty) return;
    await _printBatch(name.trim());
  }

  /// كتابة اسم الدفعة باليد — بتستخدم لو السيرفر مرجّعش قائمة دفعات
  Future<String?> _askBatchName() async {
    final ctrl = TextEditingController(text: _lastBatch);
    final name = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('إعادة طبع دفعة'),
        content: TextField(
          controller: ctrl,
          autofocus: true,
          decoration: _dec('اسم الدفعة', hint: 'زي ما كتبته وقت التوليد'),
          onSubmitted: (v) => Navigator.pop(ctx, v),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, ctrl.text), child: const Text('هات الدفعة')),
        ],
      ),
    );
    return name;
  }

  /// طباعة دفعة بالاسم: بنجيب أكوادها من السيرفر ونعمل نفس ورقة A4
  Future<void> _printBatch(String name) async {
    setState(() => _busy = true);
    try {
      final cards = await widget.api.cardsByBatch(name);
      if (!mounted) return;
      if (cards.isEmpty) {
        widget.toast('مفيش كروت بالاسم ده', error: true);
        return;
      }
      // الحجم والسعر من بروفايل أول كارت في الدفعة
      final profileId = cards.first.profileId;
      Profile? prof;
      for (final e in _profiles) {
        if (e.profile.id == profileId) prof = e.profile;
      }
      final size = prof == null
          ? ''
          : (prof.dataMb <= 0
              ? 'بدون حد'
              : '${(prof.dataMb / 1024) == (prof.dataMb / 1024).roundToDouble() ? (prof.dataMb / 1024).toStringAsFixed(0) : (prof.dataMb / 1024).toStringAsFixed(1)} جيجا');
      final price = (prof == null || prof.price <= 0)
          ? ''
          : '${prof.price == prof.price.roundToDouble() ? prof.price.toStringAsFixed(0) : prof.price.toStringAsFixed(1)} جنيه';
      setState(() {
        _lastCodes = cards.map((c) => c.code).toList();
        _lastBatch = name;
        _lastFile = null;
      });
      final bytes = await buildCardsPdf(
        codes: _lastCodes,
        arabic: await _arabicFont(),
        sizeLabel: size,
        priceLabel: price,
        template: _template,
        portalHost: _qrHost,
        showQr: _qr,
      );
      final stamp = DateTime.now().millisecondsSinceEpoch;
      final path = '${_saveDir()}${Platform.pathSeparator}cards-$stamp.pdf';
      await File(path).writeAsBytes(bytes, flush: true);
      if (!mounted) return;
      setState(() => _lastFile = path);
      widget.toast('اتطبع ${cards.length} كارت من دفعة "$name"');
    } catch (e) {
      widget.toast(e.toString(), error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openFile() async {
    final f = _lastFile;
    if (f == null) return;
    try {
      if (Platform.isWindows) {
        await Process.start('cmd', ['/c', 'start', '', f], runInShell: true);
      } else if (Platform.isMacOS) {
        await Process.start('open', [f]);
      } else {
        await Process.start('xdg-open', [f]);
      }
    } catch (e) {
      widget.toast('مش قادر أفتح الملف: $e', error: true);
    }
  }

  /// الموبايل: عمود واحد — الفورم فوق، وآخر دفعة تحته
  Widget _narrow(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 20),
      children: [
        Card(
          elevation: 0,
          shape: RoundedRectangleBorder(
            side: const BorderSide(color: Color(0xFFDDE5EE)),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('توليد دفعة كروت',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                const SizedBox(height: 12),
                DropdownButtonFormField<String>(
                  value: _profileId,
                  isExpanded: true,
                  decoration: _dec('البروفايل'),
                  items: _profiles
                      .map((e) => DropdownMenuItem(
                            value: e.profile.id,
                            child: Text('${e.profile.name} — ${e.profile.speedLabel}',
                                overflow: TextOverflow.ellipsis),
                          ))
                      .toList(),
                  onChanged: (v) => setState(() => _profileId = v),
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: _count,
                  keyboardType: TextInputType.number,
                  decoration: _dec('عدد الكروت'),
                  textInputAction: TextInputAction.next,
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: _batch,
                  decoration: _dec('اسم الدفعة', hint: 'مثال: 4 ديسمبر — محل النور'),
                  textInputAction: TextInputAction.next,
                ),
                const SizedBox(height: 10),
                TextField(
                  controller: _note,
                  decoration: _dec('ملاحظة (تظهر في تاب الكروت)'),
                ),
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
                  decoration: BoxDecoration(
                    color: const Color(0xFFF2F6FA),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: const Text('الكود: 8 أرقام عشوائية',
                      style: TextStyle(fontSize: 13, color: kDark)),
                ),
                SwitchListTile(
                  value: _print,
                  onChanged: (v) => setState(() => _print = v),
                  title: const Text('اطبع الورقة بعد التوليد', style: TextStyle(fontSize: 13)),
                  contentPadding: EdgeInsets.zero,
                ),
                SwitchListTile(
                  value: _qr && _qrHost != null,
                  onChanged: _qrHost == null ? null : (v) => setState(() => _qr = v),
                  title: const Text('QR على الكارت', style: TextStyle(fontSize: 13)),
                  subtitle: Text(
                    _qrHost == null
                        ? 'اكتب عنوان الجهاز الأول عشان الـQR يشتغل'
                        : 'بيفتح البوابة والكود جاهز · $_qrHost',
                    style: const TextStyle(fontSize: 11.5, color: Colors.black45),
                  ),
                  contentPadding: EdgeInsets.zero,
                ),
                const SizedBox(height: 6),
                const Text('شكل الكارت',
                    style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: kDark)),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    for (final t in const [1, 2, 3])
                      ChoiceChip(
                        label: Text(
                          t == 1 ? '1: مرتب' : (t == 2 ? '2: شريط الحجم' : '3: بسيط'),
                          style: const TextStyle(fontSize: 12),
                        ),
                        selected: _template == t,
                        onSelected: (_) => _setTemplate(t),
                      ),
                  ],
                ),
                const SizedBox(height: 6),
                Text(
                  _template == 3
                      ? 'الكود كبير، وتحته سطر فيه الحجم والسعر'
                      : (_template == 2
                          ? 'الحجم في شريط فوق، والسعر في مربع تحت'
                          : 'واي فاي فوق، والسعر يمين والحجم شمال'),
                  style: const TextStyle(fontSize: 11.5, color: Colors.black45),
                ),
                const SizedBox(height: 14),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    onPressed: _busy ? null : _generate,
                    icon: const Icon(Icons.add_card, size: 18),
                    label: const Text('توليد'),
                    style: FilledButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 16)),
                  ),
                ),
                const SizedBox(height: 8),
                Row(children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: _lastCodes.isEmpty || _busy ? null : _savePdf,
                      icon: const Icon(Icons.picture_as_pdf, size: 18),
                      label: const Text('حفظ PDF', style: TextStyle(fontSize: 12.5)),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: _lastFile == null ? null : _openFile,
                      icon: const Icon(Icons.open_in_new, size: 18),
                      label: const Text('فتح الملف', style: TextStyle(fontSize: 12.5)),
                    ),
                  ),
                ]),
                const SizedBox(height: 8),
                OutlinedButton.icon(
                  onPressed: _busy ? null : _reprint,
                  icon: const Icon(Icons.replay, size: 18),
                  label: const Text('إعادة طبع دفعة'),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        Card(
          elevation: 0,
          shape: RoundedRectangleBorder(
            side: const BorderSide(color: Color(0xFFDDE5EE)),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  _lastCodes.isEmpty ? 'آخر دفعة' : 'آخر دفعة: ${_lastCodes.length} كارت',
                  style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark),
                ),
                if (_lastFile != null)
                  Text('الملف: $_lastFile',
                      style: const TextStyle(fontSize: 11.5, color: Colors.black45)),
                const SizedBox(height: 8),
                if (_lastCodes.isEmpty)
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: 20),
                    child: Text('لسه مولدتش كروت',
                        textAlign: TextAlign.center,
                        style: TextStyle(color: Colors.black45)),
                  )
                else
                  for (var i = 0; i < _lastCodes.length; i++)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 5),
                      child: Row(children: [
                        SizedBox(
                          width: 32,
                          child: Text('${i + 1}',
                              style: const TextStyle(fontSize: 12, color: Colors.black38)),
                        ),
                        Text(_lastCodes[i],
                            style: const TextStyle(
                                fontFamily: 'monospace',
                                fontSize: 15,
                                fontWeight: FontWeight.bold)),
                      ]),
                    ),
              ],
            ),
          ),
        ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    if (isNarrow(context)) return _narrow(context);
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            flex: 4,
            child: Card(
              elevation: 0,
              shape: RoundedRectangleBorder(
                side: const BorderSide(color: Color(0xFFDDE5EE)),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const Text('توليد دفعة كروت',
                        style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                    const SizedBox(height: 14),
                    DropdownButtonFormField<String>(
                      value: _profileId,
                      decoration: _dec('البروفايل'),
                      items: _profiles
                          .map((e) => DropdownMenuItem(
                                value: e.profile.id,
                                child: Text('${e.profile.name} — ${e.profile.speedLabel}'),
                              ))
                          .toList(),
                      onChanged: (v) => setState(() => _profileId = v),
                    ),
                    const SizedBox(height: 12),
                    Row(children: [
                      Expanded(
                        child: TextField(
                          controller: _count,
                          keyboardType: TextInputType.number,
                          decoration: _dec('عدد الكروت'),
                          textInputAction: TextInputAction.next,
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        flex: 2,
                        child: TextField(
                          controller: _batch,
                          decoration: _dec('اسم الدفعة', hint: 'مثال: 4 ديسمبر — محل النور'),
                          textInputAction: TextInputAction.next,
                        ),
                      ),
                    ]),
                    const SizedBox(height: 12),
                    TextField(
                      controller: _note,
                      decoration: _dec('ملاحظة (تظهر في تاب الكروت)'),
                      textInputAction: TextInputAction.next,
                    ),
                    const SizedBox(height: 12),
                    Row(children: [
                      Expanded(
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
                          decoration: BoxDecoration(
                            color: const Color(0xFFF2F6FA),
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: const Text('الكود: 8 أرقام عشوائية',
                              style: TextStyle(fontSize: 13, color: kDark)),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: SwitchListTile(
                          value: _print,
                          onChanged: (v) => setState(() => _print = v),
                          title: const Text('اطبع الورقة بعد التوليد',
                              style: TextStyle(fontSize: 13)),
                          contentPadding: EdgeInsets.zero,
                        ),
                      ),
                    ]),
                    const SizedBox(height: 4),
                    SwitchListTile(
                      value: _qr && _qrHost != null,
                      onChanged: _qrHost == null ? null : (v) => setState(() => _qr = v),
                      title: const Text('QR على الكارت', style: TextStyle(fontSize: 13)),
                      subtitle: Text(
                        _qrHost == null
                            ? 'اكتب عنوان الجهاز الأول عشان الـQR يشتغل'
                            : 'بيفتح البوابة والكود جاهز · $_qrHost',
                        style: const TextStyle(fontSize: 11.5, color: Colors.black45),
                      ),
                      contentPadding: EdgeInsets.zero,
                    ),
                    const SizedBox(height: 10),
                    const Text('شكل الكارت',
                        style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: kDark)),
                    const SizedBox(height: 6),
                    Row(children: [
                      for (final t in const [1, 2, 3]) ...[
                        ChoiceChip(
                          label: Text(
                            t == 1 ? '1: مرتب' : (t == 2 ? '2: شريط الحجم' : '3: بسيط'),
                            style: const TextStyle(fontSize: 12.5),
                          ),
                          selected: _template == t,
                          onSelected: (_) => _setTemplate(t),
                        ),
                        const SizedBox(width: 8),
                      ],
                      Expanded(
                        child: Text(
                          _template == 3
                              ? 'الكود كبير، وتحته سطر فيه الحجم والسعر'
                              : (_template == 2
                                  ? 'الحجم في شريط فوق، والسعر في مربع تحت'
                                  : 'واي فاي فوق، والسعر يمين والحجم شمال'),
                          style: const TextStyle(fontSize: 11.5, color: Colors.black45),
                        ),
                      ),
                    ]),
                    const SizedBox(height: 14),
                    Row(children: [
                      FilledButton.icon(
                        onPressed: _busy ? null : _generate,
                        icon: const Icon(Icons.add_card, size: 18),
                        label: const Text('توليد'),
                        style: FilledButton.styleFrom(
                            padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 16)),
                      ),
                      const SizedBox(width: 10),
                      OutlinedButton.icon(
                        onPressed: _lastCodes.isEmpty || _busy ? null : _savePdf,
                        icon: const Icon(Icons.picture_as_pdf, size: 18),
                        label: const Text('حفظ PDF'),
                      ),
                      const SizedBox(width: 8),
                      OutlinedButton.icon(
                        onPressed: _lastFile == null ? null : _openFile,
                        icon: const Icon(Icons.open_in_new, size: 18),
                        label: const Text('فتح الملف'),
                      ),
                      const SizedBox(width: 8),
                      OutlinedButton.icon(
                        onPressed: _busy ? null : _reprint,
                        icon: const Icon(Icons.replay, size: 18),
                        label: const Text('إعادة طبع دفعة'),
                      ),
                    ]),
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            flex: 5,
            child: Card(
              elevation: 0,
              shape: RoundedRectangleBorder(
                side: const BorderSide(color: Color(0xFFDDE5EE)),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(
                      _lastCodes.isEmpty
                          ? 'آخر دفعة'
                          : 'آخر دفعة: ${_lastCodes.length} كارت',
                      style: const TextStyle(
                          fontSize: 15, fontWeight: FontWeight.bold, color: kDark),
                    ),
                    const SizedBox(height: 4),
                    if (_lastFile != null)
                      Text('الملف: $_lastFile',
                          style: const TextStyle(fontSize: 11.5, color: Colors.black45)),
                    const SizedBox(height: 10),
                    Expanded(
                      child: _lastCodes.isEmpty
                          ? const Center(
                              child: Text('لسه مولدتش كروت',
                                  style: TextStyle(color: Colors.black45)))
                          : ListView.separated(
                              itemCount: _lastCodes.length,
                              separatorBuilder: (_, __) =>
                                  const Divider(height: 1, color: Color(0xFFEEF2F6)),
                              itemBuilder: (ctx, i) => Padding(
                                padding: const EdgeInsets.symmetric(vertical: 6),
                                child: Row(children: [
                                  SizedBox(
                                    width: 40,
                                    child: Text('${i + 1}',
                                        style: const TextStyle(
                                            fontSize: 12, color: Colors.black38)),
                                  ),
                                  Text(_lastCodes[i],
                                      style: const TextStyle(
                                          fontFamily: 'monospace',
                                          fontSize: 15,
                                          fontWeight: FontWeight.bold)),
                                ]),
                              ),
                            ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

// ---------------------------------------------------------------- SETTINGS

class SettingsScreen extends StatefulWidget {
  final Api api;
  final void Function(String, {bool error}) toast;
  final Future<void> Function(String base, String token, {bool remember}) onChangeConfig;
  final bool remember;
  const SettingsScreen({
    super.key,
    required this.api,
    required this.toast,
    required this.onChangeConfig,
    this.remember = true,
  });
  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  late final TextEditingController _base = TextEditingController(text: widget.api.base);
  late final TextEditingController _token = TextEditingController(text: widget.api.token);
  final TextEditingController _net = TextEditingController();
  final TextEditingController _phone = TextEditingController();
  final TextEditingController _note = TextEditingController();
  int _template = 3;
  bool _execDisabled = false;
  late bool _remember = widget.remember;
  bool _busy = false;
  String? _findMsg;

  Future<void> _find() async {
    final base = await findRouterAddress(context,
        port: RouterDiscovery.portFromAddress(_base.text));
    if (!mounted || base == null) return;
    setState(() {
      _base.text = base;
      _findMsg = 'لقيناه على $base — دوس «اختبار الاتصال»';
    });
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final s = await widget.api.getSettings();
      if (!mounted) return;
      setState(() {
        _net.text = s.netName;
        _phone.text = s.phone;
        _note.text = s.note;
        _template = s.cardTemplate;
        _execDisabled = s.execDisabled;
      });
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _test() async {
    setState(() => _busy = true);
    try {
      final api = Api(base: _base.text, token: _token.text);
      final p = await api.ping();
      widget.toast('تمام، اتصلنا (نسخة ${p.version})');
      await widget.onChangeConfig(_base.text, _token.text, remember: _remember);
    } catch (e) {
      widget.toast(e.toString(), error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _save() async {
    try {
      await widget.api.saveSettings(HotspotSettings(
        netName: _net.text.trim(),
        phone: _phone.text.trim(),
        note: _note.text.trim(),
        cardTemplate: _template,
        execDisabled: _execDisabled,
      ));
      widget.toast('اتحفظ');
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _backup() async {
    try {
      final data = await widget.api.backup();
      final dir = (Platform.isAndroid || Platform.isIOS)
          ? AppPaths.dir
          : (Platform.environment['USERPROFILE'] ?? Platform.environment['HOME'] ?? '.');
      final path =
          '$dir${Platform.pathSeparator}hotspot-backup-${DateTime.now().millisecondsSinceEpoch}.json';
      await File(path).writeAsString(const JsonEncoder.withIndent('  ').convert(data));
      widget.toast('النسخة اتحفظت: $path');
    } catch (e) {
      widget.toast(e.toString(), error: true);
    }
  }

  Future<void> _restore() async {
    final ctrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('استرجاع نسخة احتياطية'),
        content: SizedBox(
          width: dlgW(ctx, 520),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(
              controller: ctrl,
              autofocus: true,
              decoration: const InputDecoration(
                labelText: 'مسار ملف النسخة على الكمبيوتر',
                hintText: r'C:\Users\me\hotspot-backup.json',
              ),
            ),
            const SizedBox(height: 10),
            const Text(
              'الاسترجاع بيضيف الباقات والكروت الناقصة بس، ومش بيمسح اللي موجود.',
              style: TextStyle(fontSize: 12, color: Colors.black54),
            ),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('استرجع')),
        ],
      ),
    );
    if (ok != true || ctrl.text.trim().isEmpty) return;
    try {
      final text = await File(ctrl.text.trim()).readAsString();
      final data = (jsonDecode(text) as Map).cast<String, dynamic>();
      final res = await widget.api.restore(data);
      widget.toast(
          'اتضاف ${res['profiles_added']} باقة و${res['cards_added']} كارت (اتخطى ${res['cards_skipped']})');
    } catch (e) {
      widget.toast('الاسترجاع فشل: $e', error: true);
    }
  }

  /// الموبايل: الكارتين تحت بعض بعرض الشاشة
  Widget _narrow(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 20),
      children: [
        Card(
          elevation: 0,
          shape: RoundedRectangleBorder(
            side: const BorderSide(color: Color(0xFFDDE5EE)),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('الاتصال بالجهاز',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                const SizedBox(height: 12),
                TextField(controller: _base, decoration: _dec('عنوان الجهاز')),
                const SizedBox(height: 8),
                OutlinedButton.icon(
                  onPressed: _find,
                  icon: const Icon(Icons.wifi_find, size: 18),
                  label: const Text('دوّر عليه'),
                ),
                if (_findMsg != null) ...[
                  const SizedBox(height: 6),
                  Text(_findMsg!, style: const TextStyle(fontSize: 12, color: Colors.black54)),
                ],
                const SizedBox(height: 10),
                TextField(
                    controller: _token,
                    decoration: _dec('كلمة سر البرنامج'),
                    obscureText: true),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  dense: true,
                  value: _remember,
                  title: const Text('افتحني من غير ما أكتب كلمة السر كل مرة',
                      style: TextStyle(fontSize: 13)),
                  subtitle: const Text('لو قفلتها، كلمة السر مش هتتحفظ على الجهاز',
                      style: TextStyle(fontSize: 11.5)),
                  onChanged: (v) => setState(() => _remember = v),
                ),
                const SizedBox(height: 8),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton(
                    onPressed: _busy ? null : _test,
                    style: FilledButton.styleFrom(
                        padding: const EdgeInsets.symmetric(vertical: 14)),
                    child: const Text('اختبار الاتصال'),
                  ),
                ),
                const SizedBox(height: 8),
                Row(children: [
                  Expanded(
                    child: OutlinedButton(
                        onPressed: _backup,
                        child: const Text('نسخة احتياطية',
                            style: TextStyle(fontSize: 12.5))),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: OutlinedButton(
                        onPressed: _restore,
                        child: const Text('استرجاع نسخة',
                            style: TextStyle(fontSize: 12.5))),
                  ),
                ]),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  dense: true,
                  value: _execDisabled,
                  title: const Text('اقفل الطرفية (تنفيذ أوامر على الراوتر)',
                      style: TextStyle(fontSize: 13)),
                  subtitle: const Text('لما تكون مقفولة، أوامر الطرفية بتترفض',
                      style: TextStyle(fontSize: 11.5)),
                  onChanged: (v) => setState(() => _execDisabled = v),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        Card(
          elevation: 0,
          shape: RoundedRectangleBorder(
            side: const BorderSide(color: Color(0xFFDDE5EE)),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('صفحة الدخول للعميل',
                    style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                const SizedBox(height: 12),
                TextField(controller: _net, decoration: _dec('اسم الشبكة على الصفحة')),
                const SizedBox(height: 10),
                TextField(controller: _phone, decoration: _dec('رقم المحل / الواتس (اختياري)')),
                const SizedBox(height: 10),
                TextField(controller: _note, decoration: _dec('رسالة تحت الكود')),
                const SizedBox(height: 14),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton(onPressed: _save, child: const Text('حفظ')),
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    if (isNarrow(context)) return _narrow(context);
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Card(
              elevation: 0,
              shape: RoundedRectangleBorder(
                side: const BorderSide(color: Color(0xFFDDE5EE)),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                  const Text('الاتصال بالجهاز',
                      style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                  const SizedBox(height: 12),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: TextField(controller: _base, decoration: _dec('عنوان الجهاز')),
                      ),
                      const SizedBox(width: 8),
                      SizedBox(
                        height: 48,
                        child: OutlinedButton.icon(
                          onPressed: _find,
                          icon: const Icon(Icons.wifi_find, size: 18),
                          label: const Text('دوّر عليه'),
                        ),
                      ),
                    ],
                  ),
                  if (_findMsg != null) ...[
                    const SizedBox(height: 6),
                    Text(_findMsg!, style: const TextStyle(fontSize: 12, color: Colors.black54)),
                  ],
                  const SizedBox(height: 10),
                  TextField(
                      controller: _token,
                      decoration: _dec('كلمة سر البرنامج'),
                      obscureText: true),
                  const SizedBox(height: 6),
                  SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    value: _remember,
                    title: const Text('افتحني من غير ما أكتب كلمة السر كل مرة',
                        style: TextStyle(fontSize: 13)),
                    subtitle: const Text(
                        'لو قفلتها، كلمة السر مش هتتحفظ على الجهاز وهتطلبها كل مرة',
                        style: TextStyle(fontSize: 11.5)),
                    onChanged: (v) => setState(() => _remember = v),
                  ),
                  const SizedBox(height: 10),
                  Row(children: [
                    FilledButton(onPressed: _busy ? null : _test, child: const Text('اختبار الاتصال')),
                    const SizedBox(width: 8),
                    OutlinedButton(onPressed: _backup, child: const Text('نسخة احتياطية')),
                    const SizedBox(width: 8),
                    OutlinedButton(onPressed: _restore, child: const Text('استرجاع نسخة')),
                  ]),
                  const SizedBox(height: 6),
                  SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    value: _execDisabled,
                    title: const Text('اقفل الطرفية (تنفيذ أوامر على الراوتر)',
                        style: TextStyle(fontSize: 13)),
                    subtitle: const Text(
                        'لما تكون مقفولة، /api/exec بيرفض كل الأوامر. سيبها مفتوحة لو انت بس اللي بتستخدم التطبيق.',
                        style: TextStyle(fontSize: 11.5)),
                    onChanged: (v) => setState(() => _execDisabled = v),
                  ),
                  Row(children: [
                  ]),
                ]),
              ),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Card(
              elevation: 0,
              shape: RoundedRectangleBorder(
                side: const BorderSide(color: Color(0xFFDDE5EE)),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                  const Text('صفحة الدخول للعميل',
                      style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: kDark)),
                  const SizedBox(height: 12),
                  TextField(controller: _net, decoration: _dec('اسم الشبكة على الصفحة')),
                  const SizedBox(height: 10),
                  TextField(controller: _phone, decoration: _dec('رقم المحل / الواتس (اختياري)')),
                  const SizedBox(height: 10),
                  TextField(controller: _note, decoration: _dec('رسالة تحت الكود')),
                  const SizedBox(height: 14),
                  Align(
                    alignment: Alignment.centerRight,
                    child: FilledButton(onPressed: _save, child: const Text('حفظ')),
                  ),
                ]),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

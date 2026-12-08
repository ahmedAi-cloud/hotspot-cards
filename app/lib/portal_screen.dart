import 'dart:convert';
import 'dart:io';

import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart';

import 'api.dart';
import 'layout.dart';
import 'models.dart';

/// بتحط CSS جوه الصفحة: في <style> قبل </head>، ولو مفيش head في الآخر.
String wrapCssIntoPage(String page, String css) {
  final block = '<style>\n$css\n</style>';
  final i = page.toLowerCase().lastIndexOf('</head>');
  if (i >= 0) return page.substring(0, i) + block + page.substring(i);
  return '$page\n$block';
}

class PortalScreen extends StatefulWidget {
  final Api api;
  final void Function(String msg, {bool error}) toast;
  const PortalScreen({super.key, required this.api, required this.toast});
  @override
  State<PortalScreen> createState() => _PortalScreenState();
}

class _PortalScreenState extends State<PortalScreen> {
  final TextEditingController _editor = TextEditingController();
  PortalDesign? _design;
  int _page = 0;
  bool _loading = true;
  String? _error;

  static const _pages = ['صفحة الدخول', 'صفحة الحالة', 'صفحة الأسعار'];

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _editor.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final d = await widget.api.portal();
      if (!mounted) return;
      setState(() {
        _design = d;
        _editor.text = _customFor(_page);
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

  String _customFor(int i) {
    final d = _design;
    if (d == null) return '';
    if (i == 0) return d.login;
    if (i == 1) return d.status;
    return d.prices;
  }

  String _defaultFor(int i) {
    final d = _design;
    if (d == null) return '';
    if (i == 0) return d.defLogin;
    if (i == 1) return d.defStatus;
    return d.defPrices;
  }

  void _switchPage(int i) {
    setState(() {
      _page = i;
      _editor.text = _customFor(i);
    });
  }



  Future<void> _save() async {
    final d = _design;
    if (d == null) return;
    final text = _editor.text;
    final login = _page == 0 ? text : d.login;
    final status = _page == 1 ? text : d.status;
    final prices = _page == 2 ? text : d.prices;
    try {
      await widget.api.savePortal(login: login, status: status, prices: prices);
      widget.toast('التصميم اتحفظ واتطبق على البوابة');
      await _load();
    } catch (e) {
      widget.toast('مش اتحفظ: $e', error: true);
    }
  }

  Future<void> _reset() async {
    final sure = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('استرجاع التصميم الافتراضي'),
        content: const Text('هيرجع التصميم الغامق الأحمر لكل الصفحات. متأكد؟'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('لا')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('رجّع')),
        ],
      ),
    );
    if (sure != true) return;
    try {
      await widget.api.resetPortal();
      widget.toast('رجع التصميم الافتراضي');
      await _load();
    } catch (e) {
      widget.toast('فشل: $e', error: true);
    }
  }

  void _copyDefault() {
    setState(() => _editor.text = _defaultFor(_page));
    widget.toast('نسخت التصميم الافتراضي — عدّل براحتك واحفظ');
  }

  /// رفع ملف تصميم: HTML بياخد مكان الصفحة، وCSS بيتحط جوه <style> في نفس الصفحة.
  /// مش بنحفظ تلقائي — المستخدم بيراجع وبعدين يدوس «حفظ وتطبيق».
  Future<void> _pickFile() async {
    // .txt كمان: واتساب مايبعتش .html، فالتصميم ممكن يوصل كملف نصي.
    const group = XTypeGroup(label: 'HTML أو CSS', extensions: ['html', 'htm', 'css', 'txt']);
    XFile? file;
    try {
      file = await openFile(acceptedTypeGroups: const [group]);
    } catch (e) {
      widget.toast('مش قادر أفتح نافذة الملفات: $e', error: true);
      return;
    }
    if (file == null) return;
    String text;
    try {
      final bytes = await file.readAsBytes();
      text = utf8.decode(bytes, allowMalformed: true);
    } catch (e) {
      widget.toast('مش قادر أقرا الملف: $e', error: true);
      return;
    }
    final name = file.name.toLowerCase();
    if (text.trim().isEmpty) {
      widget.toast('الملف فاضي', error: true);
      return;
    }
    setState(() {
      if (name.endsWith('.css')) {
        _editor.text = wrapCssIntoPage(_editor.text, text);
      } else {
        // .html و.htm و.txt كلهم محتوى صفحة
        _editor.text = text;
      }
    });
    widget.toast(name.endsWith('.css')
        ? 'الـCSS اتحط جوه الصفحة — راجعه وبعدين «حفظ وتطبيق»'
        : 'الملف اتحط في المحرر — راجعه وبعدين «حفظ وتطبيق»');
  }

  void _showVars() {
    final d = _design;
    if (d == null) return;
    showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('المتغيرات اللي تقدر تستخدمها'),
        content: SizedBox(
          width: dlgW(ctx, 460),
          child: SingleChildScrollView(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'حط أي متغير في التصميم بالشكل {{اسم_المتغير}} وهيتبدل بالقيمة وقت العرض.',
                  style: TextStyle(fontSize: 12.5),
                ),
                const SizedBox(height: 10),
                ...d.vars.map((v) => Padding(
                      padding: const EdgeInsets.symmetric(vertical: 2),
                      child: Text('{{$v}}',
                          style: const TextStyle(fontFamily: 'Consolas', fontSize: 12.5)),
                    )),
                if (_page == 2) ...[
                  const SizedBox(height: 14),
                  const Text(
                    'عشان تتحكم في أعمدة جدول الباقات بنفسك (تزود/تشيل عمود) من غير ما '
                    'تحتاج تحديث للبرنامج: حط صف الجدول مرة واحدة بين {{#rows}} و{{/rows}}، '
                    'وهو هيتكرر لكل باقة بالمتغيرات دي:',
                    style: TextStyle(fontSize: 12.5),
                  ),
                  const SizedBox(height: 6),
                  ...d.rowVars.map((v) => Padding(
                        padding: const EdgeInsets.symmetric(vertical: 2),
                        child: Text('{{$v}}',
                            style: const TextStyle(fontFamily: 'Consolas', fontSize: 12.5)),
                      )),
                ],
                const SizedBox(height: 10),
                const Text(
                  'مهم: صفحة الدخول لازم يكون فيها فورم بيروح على /login وفيه حقل اسمه code.',
                  style: TextStyle(fontSize: 12, color: Colors.red),
                ),
              ],
            ),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('تمام')),
        ],
      ),
    );
  }

  Future<void> _preview() async {
    var base = widget.api.base.trim();
    if (!base.startsWith('http')) base = 'http://$base';
    final url = '$base/fas';
    if (!Platform.isWindows) {
      widget.toast('افتح الرابط ده يدوي: $url', error: true);
      return;
    }
    try {
      await Process.start('cmd', ['/c', 'start', '', url]);
      widget.toast('فتحت البوابة في المتصفح: $url');
    } catch (e) {
      widget.toast('مش قادر أفتح المتصفح: $e', error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_error != null) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(_error!, style: const TextStyle(color: Colors.red)),
          const SizedBox(height: 10),
          FilledButton(onPressed: _load, child: const Text('جرب تاني')),
        ]),
      );
    }
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(children: [
        Wrap(
          spacing: 6,
          runSpacing: 6,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            ...List.generate(_pages.length, (i) {
              return ChoiceChip(
                label: Text(_pages[i]),
                selected: _page == i,
                onSelected: (_) => _switchPage(i),
              );
            }),
            TextButton.icon(
              onPressed: _showVars,
              icon: const Icon(Icons.help_outline, size: 16),
              label: const Text('المتغيرات'),
            ),
            TextButton.icon(
              onPressed: _copyDefault,
              icon: const Icon(Icons.content_copy, size: 16),
              label: const Text('انسخ الافتراضي'),
            ),
            TextButton.icon(
              onPressed: _pickFile,
              icon: const Icon(Icons.upload_file, size: 16),
              label: const Text('رفع ملف'),
            ),
            TextButton.icon(
              onPressed: _preview,
              icon: const Icon(Icons.open_in_browser, size: 16),
              label: const Text('معاينة'),
            ),
            OutlinedButton.icon(
              onPressed: _reset,
              icon: const Icon(Icons.restore, size: 16),
              label: const Text('الافتراضي'),
            ),
            FilledButton.icon(
              onPressed: _save,
              icon: const Icon(Icons.save_outlined, size: 16),
              label: const Text('حفظ وتطبيق'),
            ),
          ],
        ),
        const SizedBox(height: 10),
        Container(
          width: double.infinity,
          margin: const EdgeInsets.only(bottom: 8),
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          decoration: BoxDecoration(
            color: const Color(0xFFFFF4E5),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: const Color(0xFFFFD79A)),
          ),
          child: const Text(
            'خد بالك: التصميم ده بيظهر لكل عميل على الشبكة. متحطش فيه سكربت من مصدر مش موثوق — أي كود جافاسكربت هيتنفذ على أجهزة عملائك.',
            style: TextStyle(fontSize: 12, color: Color(0xFF8A5A00)),
          ),
        ),
        Expanded(
          child: TextField(
            controller: _editor,
            maxLines: null,
            expands: true,
            style: const TextStyle(fontFamily: 'Consolas', fontSize: 12.5),
            decoration: const InputDecoration(
              border: OutlineInputBorder(),
              alignLabelWithHint: true,
              labelText: 'HTML/CSS الصفحة',
            ),
          ),
        ),
      ]),
    );
  }
}

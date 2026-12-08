import 'dart:io';

import 'package:flutter/material.dart';

import 'api.dart';
import 'app_paths.dart';
import 'layout.dart';
import 'models.dart';

const _mono = TextStyle(fontFamily: 'Consolas', fontSize: 13);

String _dateLabel(int unix) {
  if (unix <= 0) return '';
  final d = DateTime.fromMillisecondsSinceEpoch(unix * 1000);
  String two(int v) => v.toString().padLeft(2, '0');
  return '${d.year}-${two(d.month)}-${two(d.day)} ${two(d.hour)}:${two(d.minute)}';
}

String _defaultDownloadDir() {
  if (Platform.isAndroid || Platform.isIOS) return AppPaths.dir;
  final home = Platform.environment['USERPROFILE'] ?? '';
  if (home.isEmpty) return Directory.current.path;
  final dl = '$home\\Downloads';
  return Directory(dl).existsSync() ? dl : home;
}

class FilesScreen extends StatefulWidget {
  final Api api;
  final void Function(String msg, {bool error}) toast;
  const FilesScreen({super.key, required this.api, required this.toast});
  @override
  State<FilesScreen> createState() => _FilesScreenState();
}

class _FilesScreenState extends State<FilesScreen> {
  final TextEditingController _pathCtrl = TextEditingController(text: '/');
  FileListing? _listing;
  bool _loading = false;
  String? _error;
  String _selected = '';

  @override
  void initState() {
    super.initState();
    _load('/');
  }

  @override
  void dispose() {
    _pathCtrl.dispose();
    super.dispose();
  }

  Future<void> _load(String path) async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final l = await widget.api.listFiles(path);
      if (!mounted) return;
      setState(() {
        _listing = l;
        _pathCtrl.text = l.path;
        _selected = '';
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

  Future<void> _upload() async {
    final dir = _listing?.path ?? '/';
    final nameCtrl = TextEditingController();
    final pathCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('رفع ملف للراوتر'),
        content: SizedBox(
          width: dlgW(ctx, 520),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(
              controller: pathCtrl,
              autofocus: true,
              decoration: const InputDecoration(
                labelText: 'مسار الملف على الكمبيوتر',
                hintText: r'C:\Users\me\Desktop\logo.png',
              ),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: nameCtrl,
              decoration: const InputDecoration(
                labelText: 'اسم الملف على الراوتر (اختياري)',
              ),
            ),
            const SizedBox(height: 10),
            Text('هيترفع في: $dir', style: const TextStyle(fontSize: 12, color: Colors.black54)),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('ارفع')),
        ],
      ),
    );
    if (ok != true) return;
    final local = pathCtrl.text.trim();
    if (local.isEmpty) return;
    try {
      final f = File(local);
      if (!await f.exists()) {
        widget.toast('الملف مش موجود على الكمبيوتر', error: true);
        return;
      }
      final bytes = await f.readAsBytes();
      var name = nameCtrl.text.trim();
      if (name.isEmpty) {
        final parts = local.split(Platform.pathSeparator);
        name = parts.isEmpty ? 'file' : parts.last;
      }
      setState(() => _loading = true);
      await widget.api.uploadFile(dir, name, bytes);
      if (!mounted) return;
      widget.toast('اترفع: $name (${humanBytes(bytes.length)})');
      await _load(dir);
    } catch (e) {
      if (!mounted) return;
      setState(() => _loading = false);
      widget.toast('الرفع فشل: $e', error: true);
    }
  }

  Future<void> _download(RemoteFile f) async {
    final destCtrl = TextEditingController(text: _defaultDownloadDir());
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('تنزيل ${f.name}'),
        content: SizedBox(
          width: dlgW(ctx, 520),
          child: TextField(
            controller: destCtrl,
            autofocus: true,
            decoration: const InputDecoration(labelText: 'المجلد على الكمبيوتر'),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('نزّل')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      setState(() => _loading = true);
      final bytes = await widget.api.downloadFile(f.path);
      final dir = Directory(destCtrl.text.trim());
      if (!await dir.exists()) await dir.create(recursive: true);
      final out = File('${dir.path}${Platform.pathSeparator}${f.name}');
      await out.writeAsBytes(bytes);
      if (!mounted) return;
      setState(() => _loading = false);
      widget.toast('اتنزل في ${out.path}');
    } catch (e) {
      if (!mounted) return;
      setState(() => _loading = false);
      widget.toast('التنزيل فشل: $e', error: true);
    }
  }

  Future<void> _newFolder() async {
    final nameCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('مجلد جديد'),
        content: TextField(
          controller: nameCtrl,
          autofocus: true,
          decoration: const InputDecoration(labelText: 'اسم المجلد'),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('اعمل')),
        ],
      ),
    );
    if (ok != true || nameCtrl.text.trim().isEmpty) return;
    final base = _listing?.path ?? '/';
    final p = base == '/' ? '/${nameCtrl.text.trim()}' : '$base/${nameCtrl.text.trim()}';
    try {
      await widget.api.makeDir(p);
      await _load(base);
    } catch (e) {
      widget.toast('فشل: $e', error: true);
    }
  }

  Future<void> _rename(RemoteFile f) async {
    final ctrl = TextEditingController(text: f.name);
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('تغيير الاسم'),
        content: TextField(controller: ctrl, autofocus: true),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('احفظ')),
        ],
      ),
    );
    if (ok != true || ctrl.text.trim().isEmpty) return;
    final dir = f.path.substring(0, f.path.lastIndexOf('/'));
    try {
      await widget.api.renamePath(f.path, '$dir/${ctrl.text.trim()}');
      await _load(_listing?.path ?? '/');
    } catch (e) {
      widget.toast('فشل: $e', error: true);
    }
  }

  Future<void> _delete(RemoteFile f) async {
    final sure = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('حذف'),
        content: Text('متأكد إنك عايز تحذف ${f.name}؟'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('لا')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('احذف')),
        ],
      ),
    );
    if (sure != true) return;
    try {
      await widget.api.deletePath(f.path);
      await _load(_listing?.path ?? '/');
    } catch (e) {
      widget.toast('الحذف فشل: $e', error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = _listing;
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(children: [
        Row(children: [
          IconButton(
            tooltip: 'أعلى',
            onPressed: (l == null || l.parent.isEmpty) ? null : () => _load(l.parent),
            icon: const Icon(Icons.arrow_upward, size: 18),
          ),
          Expanded(
            child: TextField(
              controller: _pathCtrl,
              style: _mono,
              onSubmitted: (v) => _load(v.trim().isEmpty ? '/' : v.trim()),
              decoration: const InputDecoration(
                isDense: true,
                labelText: 'المسار',
                border: OutlineInputBorder(),
              ),
            ),
          ),
          const SizedBox(width: 8),
          IconButton(
            tooltip: 'تحديث',
            onPressed: () => _load(_pathCtrl.text.trim()),
            icon: const Icon(Icons.refresh, size: 18),
          ),
          const SizedBox(width: 8),
          OutlinedButton.icon(
            onPressed: _newFolder,
            icon: const Icon(Icons.create_new_folder_outlined, size: 16),
            label: const Text('مجلد'),
          ),
          const SizedBox(width: 8),
          FilledButton.icon(
            onPressed: _upload,
            icon: const Icon(Icons.upload_file, size: 16),
            label: const Text('رفع ملف'),
          ),
        ]),
        const SizedBox(height: 10),
        if (_error != null)
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(10),
            margin: const EdgeInsets.only(bottom: 8),
            decoration: BoxDecoration(
              color: Colors.red.shade50,
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(_error!, style: TextStyle(color: Colors.red.shade800, fontSize: 12.5)),
          ),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : (l == null || l.entries.isEmpty)
                  ? const Center(
                      child: Text('المجلد فاضي', style: TextStyle(color: Colors.black45)))
                  : ListView.separated(
                      itemCount: l.entries.length,
                      separatorBuilder: (_, __) => const Divider(height: 1),
                      itemBuilder: (ctx, i) {
                        final f = l.entries[i];
                        final sel = _selected == f.path;
                        return ListTile(
                          dense: true,
                          selected: sel,
                          onTap: () {
                            if (f.dir) {
                              _load(f.path);
                            } else {
                              setState(() => _selected = sel ? '' : f.path);
                            }
                          },
                          leading: Icon(
                            f.dir ? Icons.folder : Icons.insert_drive_file_outlined,
                            size: 20,
                            color: f.dir ? const Color(0xFFE0A400) : Colors.blueGrey,
                          ),
                          title: Text(f.name, style: _mono),
                          subtitle: Text(
                            f.dir ? 'مجلد · ${f.mode}' : '${f.sizeLabel} · ${_dateLabel(f.mtime)}',
                            style: const TextStyle(fontSize: 11.5),
                          ),
                          trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                            if (!f.dir)
                              IconButton(
                                tooltip: 'تنزيل',
                                onPressed: () => _download(f),
                                icon: const Icon(Icons.download, size: 18),
                              ),
                            IconButton(
                              tooltip: 'تغيير الاسم',
                              onPressed: () => _rename(f),
                              icon: const Icon(Icons.drive_file_rename_outline, size: 18),
                            ),
                            IconButton(
                              tooltip: 'حذف',
                              onPressed: () => _delete(f),
                              icon: const Icon(Icons.delete_outline, size: 18),
                            ),
                          ]),
                        );
                      },
                    ),
        ),
      ]),
    );
  }
}

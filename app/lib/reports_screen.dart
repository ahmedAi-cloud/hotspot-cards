import 'dart:io';

import 'package:flutter/material.dart';

import 'api.dart';
import 'app_paths.dart';
import 'layout.dart';

class ReportsScreen extends StatefulWidget {
  final Api api;
  final void Function(String msg, {bool error}) toast;
  const ReportsScreen({super.key, required this.api, required this.toast});
  @override
  State<ReportsScreen> createState() => _ReportsScreenState();
}

class _ReportsScreenState extends State<ReportsScreen> {
  final TextEditingController _from = TextEditingController();
  final TextEditingController _to = TextEditingController();
  List<Map<String, dynamic>> _days = const [];
  Map<String, dynamic> _total = const {};
  bool _loading = false;
  String? _error;

  String _fmt(DateTime d) =>
      '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

  @override
  void initState() {
    super.initState();
    final now = DateTime.now();
    _from.text = _fmt(now.subtract(const Duration(days: 30)));
    _to.text = _fmt(now);
    _load();
  }

  @override
  void dispose() {
    _from.dispose();
    _to.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final d = await widget.api.salesReport(from: _from.text.trim(), to: _to.text.trim());
      if (!mounted) return;
      setState(() {
        _days = ((d['days'] as List?) ?? [])
            .map((e) => (e as Map).cast<String, dynamic>())
            .toList();
        _total = ((d['total'] ?? {}) as Map).cast<String, dynamic>();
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

  Future<void> _export() async {
    try {
      final bytes = await widget.api.salesCsv(from: _from.text.trim(), to: _to.text.trim());
      final dir = (Platform.isAndroid || Platform.isIOS)
          ? AppPaths.dir
          : (Platform.environment['USERPROFILE'] ?? Directory.current.path);
      final path = '$dir${Platform.pathSeparator}hotspot-sales-${_from.text}-${_to.text}.csv';
      await File(path).writeAsBytes(bytes);
      widget.toast('التقرير اتحفظ: $path');
    } catch (e) {
      widget.toast('التصدير فشل: $e', error: true);
    }
  }

  String _n(dynamic v) {
    if (v is num) {
      return v == v.roundToDouble() ? '${v.round()}' : v.toStringAsFixed(2);
    }
    return '0';
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        if (isNarrow(context)) ...[
          Row(children: [
            SizedBox(
              width: 150,
              child: TextField(
                controller: _from,
                decoration: const InputDecoration(
                  isDense: true,
                  labelText: 'من (سنة-شهر-يوم)',
                  border: OutlineInputBorder(),
                ),
              ),
            ),
            const SizedBox(width: 10),
            SizedBox(
              width: 150,
              child: TextField(
                controller: _to,
                decoration: const InputDecoration(
                  isDense: true,
                  labelText: 'إلى',
                  border: OutlineInputBorder(),
                ),
              ),
            ),
          ]),
          const SizedBox(height: 8),
          Row(children: [
            Expanded(
              child: FilledButton.icon(
                onPressed: _loading ? null : _load,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('اعرض'),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _export,
                icon: const Icon(Icons.download, size: 16),
                label: const Text('تصدير CSV'),
              ),
            ),
          ]),
          if (_total.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(
                'كروت: ${_n(_total['activated'])}  ·  الإيراد: ${_n(_total['revenue'])} جنيه  ·  استهلاك: ${_n(_total['used_mb'])} ميجا',
                style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.bold),
              ),
            ),
        ] else
          Row(children: [
          SizedBox(
            width: 150,
            child: TextField(
              controller: _from,
              decoration: const InputDecoration(
                isDense: true,
                labelText: 'من (سنة-شهر-يوم)',
                border: OutlineInputBorder(),
              ),
            ),
          ),
          const SizedBox(width: 10),
          SizedBox(
            width: 150,
            child: TextField(
              controller: _to,
              decoration: const InputDecoration(
                isDense: true,
                labelText: 'إلى',
                border: OutlineInputBorder(),
              ),
            ),
          ),
          const SizedBox(width: 10),
          FilledButton.icon(
            onPressed: _loading ? null : _load,
            icon: const Icon(Icons.refresh, size: 16),
            label: const Text('اعرض'),
          ),
          const SizedBox(width: 8),
          OutlinedButton.icon(
            onPressed: _export,
            icon: const Icon(Icons.download, size: 16),
            label: const Text('تصدير CSV'),
          ),
          const Spacer(),
          if (_total.isNotEmpty)
            Text(
              'كروت: ${_n(_total['activated'])}  ·  الإيراد: ${_n(_total['revenue'])} جنيه  ·  استهلاك: ${_n(_total['used_mb'])} ميجا',
              style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold),
            ),
        ]),
        const SizedBox(height: 12),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 13)),
          ),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : _days.isEmpty
                  ? const Center(
                      child: Text('مفيش مبيعات في الفترة دي',
                          style: TextStyle(color: Colors.black45, fontSize: 15)))
                  : ListView.separated(
                      itemCount: _days.length,
                      separatorBuilder: (_, __) => const Divider(height: 1),
                      itemBuilder: (ctx, i) {
                        final d = _days[i];
                        return ListTile(
                          dense: true,
                          leading: const Icon(Icons.calendar_today_outlined, size: 18),
                          title: Text('${d['day']}',
                              style: const TextStyle(fontFamily: 'Consolas', fontSize: 13)),
                          subtitle: Text(
                            '${_n(d['activated'])} كارت · ${_n(d['revenue'])} جنيه · ${_n(d['used_mb'])} ميجا',
                            style: const TextStyle(fontSize: 12),
                          ),
                        );
                      },
                    ),
        ),
      ]),
    );
  }
}

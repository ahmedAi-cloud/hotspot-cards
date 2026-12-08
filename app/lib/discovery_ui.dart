import 'dart:async';

import 'package:flutter/material.dart';

import 'discovery.dart';
import 'layout.dart';

/// بيدوّر على الراوتر في الشبكة ويرجّع العنوان اللي المستخدم اختاره، أو null.
///
/// لو لقى راوتر واحد بيرجع عنوانه على طول، ولو لقى أكتر من واحد بيعرضهم
/// ويختار منه، ولو ملقاش حاجة بيقول له يتأكد من الشبكة.
Future<String?> findRouterAddress(BuildContext context, {int? port}) {
  return showDialog<String>(
    context: context,
    barrierDismissible: false,
    builder: (_) => RouterDiscoveryDialog(port: port ?? RouterDiscovery.defaultPort),
  );
}

class RouterDiscoveryDialog extends StatefulWidget {
  final int port;
  const RouterDiscoveryDialog({super.key, required this.port});
  @override
  State<RouterDiscoveryDialog> createState() => _RouterDiscoveryDialogState();
}

class _RouterDiscoveryDialogState extends State<RouterDiscoveryDialog> {
  int _done = 0;
  int _total = 0;
  bool _running = true;
  List<RouterHit> _hits = const [];
  String? _error;
  bool _closed = false;

  @override
  void initState() {
    super.initState();
    _start();
  }

  void _finish(String? base) {
    if (_closed || !mounted) return;
    _closed = true;
    Navigator.of(context).pop(base);
  }

  Future<void> _start() async {
    setState(() {
      _running = true;
      _done = 0;
      _total = 0;
      _hits = const [];
      _error = null;
    });
    try {
      final hits = await RouterDiscovery.scan(
        port: widget.port,
        onProgress: (p) {
          if (!mounted) return;
          setState(() {
            _done = p.done;
            _total = p.total;
            _hits = p.hits;
          });
        },
      );
      if (!mounted) return;
      setState(() {
        _running = false;
        _hits = hits;
      });
      if (hits.isEmpty) {
        setState(() => _error = 'مالقيناش الراوتر. اتأكد إن الجهاز على نفس شبكة الراوتر '
            '(واي فاي أو كابل) وإن hotspotd شغال عليه.');
        return;
      }
      if (hits.length == 1) {
        // راوتر واحد: بناخده على طول زي Winbox
        await Future<void>.delayed(const Duration(milliseconds: 400));
        _finish(hits.first.base);
      }
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _running = false;
        _error = 'البحث اتوقف: $e';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final pct = _total == 0 ? null : (_done / _total).clamp(0.0, 1.0).toDouble();
    return AlertDialog(
      title: const Text('بندور على الراوتر في الشبكة'),
      content: SizedBox(
        width: dlgW(context, 440),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              'زي Winbox: بيلف على أجهزة الشبكة ويسأل كل واحد منهم، والراوتر '
              'اللي عليه خدمة الكروت بيرد لوحده.',
              style: TextStyle(fontSize: 12.5, color: Colors.grey.shade700),
            ),
            const SizedBox(height: 14),
            if (_running) ...[
              LinearProgressIndicator(value: pct),
              const SizedBox(height: 8),
              Text(
                _total == 0
                    ? 'بنجهّز قائمة الأجهزة...'
                    : 'اتفحص $_done من $_total جهاز',
                style: const TextStyle(fontSize: 12.5, color: Colors.black54),
              ),
            ],
            if (_hits.isNotEmpty) ...[
              const SizedBox(height: 10),
              for (final h in _hits)
                Card(
                  elevation: 0,
                  margin: const EdgeInsets.only(bottom: 6),
                  shape: RoundedRectangleBorder(
                    side: BorderSide(color: Theme.of(context).colorScheme.primary.withValues(alpha: 0.4)),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: ListTile(
                    dense: true,
                    leading: const Icon(Icons.router_outlined, size: 20),
                    title: Text(h.base, style: const TextStyle(fontFamily: 'Consolas', fontSize: 13.5)),
                    subtitle: Text('نسخة ${h.version}', style: const TextStyle(fontSize: 11.5)),
                    onTap: () => _finish(h.base),
                  ),
                ),
              if (_running)
                Text('لسه بندور... لو راوترك ظهر فوق دوس عليه على طول.',
                    style: const TextStyle(fontSize: 11.5, color: Colors.black54)),
            ],
            if (_error != null) ...[
              const SizedBox(height: 10),
              Text(_error!, style: const TextStyle(color: Colors.red, fontSize: 12.5, height: 1.5)),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _running ? null : () => _finish(null),
          child: const Text('قفل'),
        ),
        if (!_running)
          TextButton(onPressed: _start, child: const Text('جرّب تاني')),
      ],
    );
  }
}

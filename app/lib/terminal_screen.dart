import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart';

class TerminalScreen extends StatefulWidget {
  final Api api;
  final void Function(String msg, {bool error}) toast;
  const TerminalScreen({super.key, required this.api, required this.toast});
  @override
  State<TerminalScreen> createState() => _TerminalScreenState();
}

class _TerminalScreenState extends State<TerminalScreen> {
  final TextEditingController _cmd = TextEditingController();
  final ScrollController _scroll = ScrollController();
  final List<String> _log = <String>[];
  final List<String> _history = <String>[];
  int _histIdx = -1;
  bool _busy = false;

  static const _quick = <String>[
    'uptime',
    'df -h',
    'free -m',
    'ndsctl status',
    'logread | tail -n 40',
    'ls -l /etc/config',
    '/etc/init.d/opennds running; /etc/init.d/dnsmasq running',
    'cat /etc/config/opennds',
  ];

  @override
  void initState() {
    super.initState();
    _log.add('اكتب أمر وشوف الناتج هنا. الأسهم فوق/تحت بترجع للأوامر اللي كتبتها.');
  }

  @override
  void dispose() {
    _cmd.dispose();
    _scroll.dispose();
    super.dispose();
  }

  Future<bool> _confirm(String cmd) async {
    if (!riskyCommand(cmd)) return true;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('تحذير: الأمر ده ممكن يغيّر الراوتر'),
        content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('الأمر:', style: TextStyle(fontSize: 12, color: Colors.black54)),
              const SizedBox(height: 4),
              Text(cmd, style: const TextStyle(fontFamily: 'Consolas', fontSize: 13)),
              const SizedBox(height: 10),
              const Text('ده تنبيه مش حماية — راجع الأمر كويس قبل ما تكمل.', style: TextStyle(fontSize: 12.5)),
            ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('إلغاء')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Colors.red.shade700),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('نفّذ'),
          ),
        ],
      ),
    );
    return ok == true;
  }

  Future<void> _run(String raw) async {
    final cmd = raw.trim();
    if (cmd.isEmpty || _busy) return;
    if (!await _confirm(cmd)) return;
    if (!mounted) return;
    setState(() {
      _busy = true;
      _log.add('\$ $cmd');
    });
    _history.add(cmd);
    _histIdx = _history.length;
    _cmd.clear();
    try {
      final r = await widget.api.exec(cmd);
      if (!mounted) return;
      setState(() {
        if (r.output.trim().isNotEmpty) _log.add(r.output.trimRight());
        if (r.note.isNotEmpty) _log.add('! ${r.note}');
        _log.add('[كود الخروج ${r.code}]');
        if (r.truncated) _log.add('[الناتج اتقص — استخدم tail أو head]');
        _busy = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _log.add('خطأ: $e');
        _busy = false;
      });
    }
    await _scrollDown();
  }

  Future<void> _scrollDown() async {
    await Future<void>.delayed(const Duration(milliseconds: 60));
    if (!_scroll.hasClients) return;
    _scroll.jumpTo(_scroll.position.maxScrollExtent);
  }

  void _historyMove(int dir) {
    if (_history.isEmpty) return;
    _histIdx = (_histIdx + dir).clamp(0, _history.length);
    if (_histIdx >= _history.length) {
      _cmd.text = '';
    } else {
      _cmd.text = _history[_histIdx];
    }
    _cmd.selection = TextSelection.collapsed(offset: _cmd.text.length);
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(children: [
        Wrap(
          spacing: 6,
          runSpacing: 6,
          children: _quick
              .map((q) => ActionChip(
                    label: Text(q, style: const TextStyle(fontSize: 11.5)),
                    onPressed: _busy ? null : () => _run(q),
                  ))
              .toList(),
        ),
        const SizedBox(height: 10),
        Expanded(
          child: Container(
            width: double.infinity,
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              color: const Color(0xFF0E1116),
              borderRadius: BorderRadius.circular(10),
            ),
            child: Scrollbar(
              controller: _scroll,
              child: SingleChildScrollView(
                controller: _scroll,
                child: SelectableText(
                  _log.join('\n'),
                  style: const TextStyle(
                    fontFamily: 'Consolas',
                    fontSize: 12.5,
                    height: 1.45,
                    color: Color(0xFFD8E2EC),
                  ),
                ),
              ),
            ),
          ),
        ),
        const SizedBox(height: 10),
        Row(children: [
          const Text('\$ ', style: TextStyle(fontFamily: 'Consolas', fontSize: 15)),
          Expanded(
            child: Focus(
              onKeyEvent: (node, event) {
                if (event is KeyDownEvent) {
                  if (event.logicalKey == LogicalKeyboardKey.arrowUp) {
                    _historyMove(-1);
                    return KeyEventResult.handled;
                  }
                  if (event.logicalKey == LogicalKeyboardKey.arrowDown) {
                    _historyMove(1);
                    return KeyEventResult.handled;
                  }
                }
                return KeyEventResult.ignored;
              },
              child: TextField(
                controller: _cmd,
                autofocus: true,
                style: const TextStyle(fontFamily: 'Consolas', fontSize: 14),
                onSubmitted: _run,
                decoration: const InputDecoration(
                  isDense: true,
                  hintText: 'مثال: logread | tail -n 30',
                  border: OutlineInputBorder(),
                ),
              ),
            ),
          ),
          const SizedBox(width: 8),
          FilledButton(
            onPressed: _busy ? null : () => _run(_cmd.text),
            child: _busy
                ? const SizedBox(
                    height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Text('نفّذ'),
          ),
          const SizedBox(width: 8),
          OutlinedButton(
            onPressed: () => setState(_log.clear),
            child: const Text('امسح'),
          ),
        ]),
      ]),
    );
  }
}

/// تنبيه (مش حماية): الأوامر اللي ممكن تغيّر الراوتر أو تكتب على /etc.
/// الفحص هنا في التطبيق، وأي حد عنده كلمة السر يقدر يعدّيه بسهولة — دوره إنه
/// يلفت النظر قبل أمر خطير، مش إنه يمنع.
final RegExp _risky = RegExp(
    r'/etc(/|\s|$)|/sbin(/|\s|$)'
    r'|(^|\s|;|&&|\||&|\(|\$\()(rm|rmdir|mv|cp|dd|tee|ln|truncate|reboot|halt|poweroff|kill|killall|pkill|opkg|apk|uci|mtd|sysupgrade|firstboot|mount|umount|chmod|chown|sed\s+-i|nft|iptables)([\s)]|$)'
    r'|/etc/init\.d/\S+\s+(stop|disable|restart|enable)'
    r'|>\s*/etc',
    caseSensitive: false);

/// أوامر قراءة بس — مش محتاجة تنبيه لو مفيش كتابة ولا استبدال أوامر جواها
final RegExp _readOnly = RegExp(
    r'^\s*(cat|less|more|head|tail|grep|ls|logread|df|free|ps|top|ifconfig|ip\s+(a|addr|route)|ndsctl\s+(status|list|json)|uci\s+show)\b');

/// الأفعال اللي بتكتب (لو ظهرت في أمر قراءة بننبّه برضه)
final RegExp _writeVerb = RegExp(
    r'(^|\s|;|&&|\||\$\()(rm|mv|cp|dd|tee|ln|truncate|sed\s+-i|uci|chmod|chown)(\s|$)',
    caseSensitive: false);

bool riskyCommand(String cmd) {
  if (!_risky.hasMatch(cmd)) return false;
  final readsOnly = _readOnly.hasMatch(cmd) &&
      !_writeVerb.hasMatch(cmd) &&
      !cmd.contains('>') &&
      !cmd.contains(r'$(');
  return !readsOnly;
}

import 'package:flutter_test/flutter_test.dart';

import 'package:hotspot_manager/portal_screen.dart';

void main() {
  test('CSS goes inside <style> before </head>', () {
    const page = '<html><head><title>x</title></head><body>hi</body></html>';
    final out = wrapCssIntoPage(page, 'body{color:red}');
    expect(out.contains('<style>\nbody{color:red}\n</style>'), isTrue);
    expect(out.indexOf('<style>') < out.indexOf('</head>'), isTrue);
    expect(out.contains('<title>x</title>'), isTrue);
  });

  test('CSS appends when the page has no head', () {
    const page = '<div>بلا هيد</div>';
    final out = wrapCssIntoPage(page, 'a{color:blue}');
    expect(out.startsWith(page), isTrue);
    expect(out.endsWith('<style>\na{color:blue}\n</style>'), isTrue);
  });

  test('head closing tag is matched regardless of case', () {
    const page = '<HTML><HEAD></HEAD><BODY></BODY></HTML>';
    final out = wrapCssIntoPage(page, 'b{color:#000}');
    expect(out.indexOf('<style>') < out.indexOf('</HEAD>'), isTrue);
  });
}

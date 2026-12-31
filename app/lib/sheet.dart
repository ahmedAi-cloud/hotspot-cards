import 'dart:math' as math;

import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;

/// الحجم اللي بيتكتب على الكارت، زي ما البروفايل متكتب: 5000 ميجا = «5 جيجا» مش
/// «4.9 جيجا»، و1500 = «1.5 جيجا». القسمة على 1000 دايمًا.
String cardSizeLabel(num dataMb) {
  if (dataMb <= 0) return 'بدون حد';
  final gb = (dataMb / 1000).toStringAsFixed(1);
  return '${gb.endsWith('.0') ? gb.substring(0, gb.length - 2) : gb} جيجا';
}

/// ورقة الطباعة: A4، 40 كارت، 4×10، 46×25 مم، أبيض وأسود، من غير QR.
/// الكارت شكل تذكرة: WIFI والكود والحجم على الشمال، وبلوك السعر الأسود على اليمين.
///
/// الدالة دي Dart عادي (مش Flutter) عشان تتحط تحت اختبار من غير بناء التطبيق:
/// الخط بيتقرأ بره وبيتبعت هنا.
Future<List<int>> buildCardsPdf({
  required List<String> codes,
  required pw.Font arabic,
  String sizeLabel = '',
  String priceLabel = '',
  int perPage = 40,
}) async {
  const mm = PdfPageFormat.mm;
  const cardW = 46 * mm;
  const cardH = 25 * mm;
  const cols = 4;
  const rows = 10;
  const dash = pw.BorderStyle(pattern: [3, 2]);

  // «5 جنيه» ← الرقم فوق والكلمة تحته
  final price = priceLabel.trim();
  final gap = price.indexOf(' ');
  final priceNumber = gap < 0 ? price : price.substring(0, gap);
  final priceUnit = gap < 0 ? '' : price.substring(gap + 1).trim();
  final hasPrice = price.isNotEmpty;

  // من غير سعر مفيش بلوك، والنص بياخد عرض الكارت كله
  const splitX = 32.7 * mm;
  final textW = hasPrice ? splitX : cardW;

  final latin = pw.Font.helveticaBold();

  /// نص بيتكبّر لحد ما يملا المساحة بتاعته، من غير ما يطلع براها
  pw.Widget fit(double w, double h, pw.Widget child) =>
      pw.SizedBox(width: w, height: h, child: pw.FittedBox(child: child));

  /// الخط العربي عندنا وزن واحد، فبنرسم الكلمة 3 مرات بفرق بسيط عشان تطلع تقيلة.
  /// الهامش عشان الحروف بتطلع شوية بره العرض المحسوب، ومن غيره أول حرف بيتقص.
  pw.Widget arabicBold(String text, PdfColor color) {
    final word = pw.Padding(
      padding: const pw.EdgeInsets.symmetric(horizontal: 3),
      child: pw.Text(text,
          style: pw.TextStyle(font: arabic, fontSize: 12, color: color),
          textDirection: pw.TextDirection.rtl),
    );
    return pw.Stack(children: [
      word,
      pw.Positioned(left: 0.25, top: 0, child: word),
      pw.Positioned(left: -0.25, top: 0, child: word),
    ]);
  }

  pw.Widget card(String? code) {
    if (code == null) return pw.SizedBox(width: cardW, height: cardH);

    return pw.Container(
      width: cardW,
      height: cardH,
      // علامة القص: على حد الكارت بالظبط
      decoration: pw.BoxDecoration(border: pw.Border.all(width: 0.5, style: dash)),
      child: pw.Stack(
        children: [
          pw.Positioned(
            left: 0,
            top: 1.2 * mm,
            child: pw.SizedBox(
              width: textW,
              child: pw.Column(
                children: [
                  pw.Text('WIFI',
                      style: pw.TextStyle(font: latin, fontSize: 8, letterSpacing: 0.8)),
                  pw.SizedBox(height: 1.2 * mm),
                  fit(
                    textW - 2.4 * mm,
                    (hasPrice ? 8 : 10) * mm,
                    pw.Text(code,
                        style: pw.TextStyle(font: latin, fontSize: 20),
                        textDirection: pw.TextDirection.ltr),
                  ),
                  pw.SizedBox(height: 0.8 * mm),
                  if (sizeLabel.trim().isNotEmpty)
                    fit(textW - 2.4 * mm, (hasPrice ? 9 : 7.5) * mm,
                        arabicBold(sizeLabel.trim(), PdfColors.black)),
                ],
              ),
            ),
          ),
          if (hasPrice) ...[
            // خط طباعة بس، جوه الكارت ومش واصل لحد القص
            pw.Positioned(
              left: splitX,
              top: 1.2 * mm,
              child: pw.Container(
                width: 0.5,
                height: cardH - 2.4 * mm,
                decoration: const pw.BoxDecoration(
                  border: pw.Border(left: pw.BorderSide(width: 0.5, style: dash)),
                ),
              ),
            ),
            pw.Positioned(
              left: 33.8 * mm,
              top: 2.1 * mm,
              child: pw.Container(
                width: 11 * mm,
                height: cardH - 4.2 * mm,
                color: PdfColors.black,
                child: pw.Column(
                  mainAxisAlignment: pw.MainAxisAlignment.center,
                  children: [
                    fit(
                      9 * mm,
                      7.5 * mm,
                      pw.Text(priceNumber,
                          style: pw.TextStyle(font: latin, fontSize: 20, color: PdfColors.white),
                          textDirection: pw.TextDirection.ltr),
                    ),
                    if (priceUnit.isNotEmpty) ...[
                      pw.SizedBox(height: 0.8 * mm),
                      fit(10 * mm, 7.5 * mm, arabicBold(priceUnit, PdfColors.white)),
                    ],
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  final doc = pw.Document(title: 'كروت الواي فاي');
  for (var start = 0; start < codes.length; start += perPage) {
    final chunk = codes.sublist(start, math.min(start + perPage, codes.length));
    doc.addPage(
      pw.Page(
        pageFormat: PdfPageFormat.a4,
        margin: const pw.EdgeInsets.all(20),
        build: (ctx) {
          final rowWidgets = <pw.Widget>[];
          for (var r = 0; r < rows; r++) {
            final cells = <pw.Widget>[];
            for (var c = 0; c < cols; c++) {
              final idx = r * cols + c;
              cells.add(card(idx < chunk.length ? chunk[idx] : null));
            }
            rowWidgets.add(pw.Row(
              mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
              children: cells,
            ));
          }
          return pw.Column(
            mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
            children: rowWidgets,
          );
        },
      ),
    );
  }
  return doc.save();
}

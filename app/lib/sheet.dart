import 'dart:math' as math;

import 'package:flutter/services.dart' show rootBundle;
import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;

/// Builds the printable A4 sheet: 40 cards per page, 4 x 10, 46 x 25 mm, black and white.
Future<List<int>> buildCardsPdf({
  required List<String> codes,
  required String limitLabel,
  required String speedLabel,
  int perPage = 40,
}) async {
  final fontData = await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf');
  final arabic = pw.Font.ttf(fontData);

  const cardW = 46 * PdfPageFormat.mm;
  const cardH = 25 * PdfPageFormat.mm;
  const cols = 4;
  const rows = 10;

  pw.Widget card(String? code) {
    if (code == null) {
      return pw.SizedBox(width: cardW, height: cardH);
    }
    return pw.Container(
      width: cardW,
      height: cardH,
      decoration: pw.BoxDecoration(
        border: pw.Border.all(width: 0.4, color: PdfColors.grey700),
      ),
      padding: const pw.EdgeInsets.symmetric(horizontal: 3, vertical: 2.5),
      child: pw.Column(
        mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
        crossAxisAlignment: pw.CrossAxisAlignment.center,
        children: [
          pw.Text(
            'واي فاي',
            style: pw.TextStyle(font: arabic, fontSize: 6.5, color: PdfColors.grey800),
            textDirection: pw.TextDirection.rtl,
          ),
          pw.Text(
            code,
            style: pw.TextStyle(font: pw.Font.courierBold(), fontSize: 13, letterSpacing: 0.8),
            textDirection: pw.TextDirection.ltr,
          ),
          pw.Row(
            mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
            children: [
              pw.Text(
                limitLabel,
                style: pw.TextStyle(font: arabic, fontSize: 6, color: PdfColors.grey800),
                textDirection: pw.TextDirection.rtl,
              ),
              pw.Text(
                speedLabel,
                style: pw.TextStyle(font: arabic, fontSize: 6, color: PdfColors.grey800),
                textDirection: pw.TextDirection.rtl,
              ),
            ],
          ),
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

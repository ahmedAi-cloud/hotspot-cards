import 'dart:math' as math;

import 'package:flutter/services.dart' show rootBundle;
import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;

/// ورقة الطباعة: A4، 40 كارت، 4×10، 46×25 مم، أبيض وأسود.
/// الكارت فيه: الكود + الحجم + السعر. من غير سرعة.
/// template: 1 مرتب / 2 شريط الحجم / 3 بسيط (الافتراضي).
Future<List<int>> buildCardsPdf({
  required List<String> codes,
  required String sizeLabel,
  required String priceLabel,
  int template = 3,
  int perPage = 40,
}) async {
  final fontData = await rootBundle.load('assets/fonts/NotoSansArabic-Regular.ttf');
  final arabic = pw.Font.ttf(fontData);

  const cardW = 46 * PdfPageFormat.mm;
  const cardH = 25 * PdfPageFormat.mm;
  const cols = 4;
  const rows = 10;

  pw.TextStyle ar(double size, {PdfColor? color}) =>
      pw.TextStyle(font: arabic, fontSize: size, color: color ?? PdfColors.black);

  pw.Widget card(String? code) {
    if (code == null) return pw.SizedBox(width: cardW, height: cardH);
    final hasPrice = priceLabel.trim().isNotEmpty;
    final codeWidget = pw.Text(
      code,
      style: pw.TextStyle(
          font: pw.Font.courierBold(), fontSize: template == 3 ? 14 : 13, letterSpacing: 1),
      textDirection: pw.TextDirection.ltr,
    );

    pw.Widget body;
    if (template == 2) {
      body = pw.Column(
        crossAxisAlignment: pw.CrossAxisAlignment.stretch,
        children: [
          pw.SizedBox(height: 1.5),
          pw.Container(
            height: 12,
            alignment: pw.Alignment.center,
            color: PdfColors.black,
            child: pw.Text(sizeLabel,
                style: ar(6.5, color: PdfColors.white), textDirection: pw.TextDirection.rtl),
          ),
          pw.Expanded(child: pw.Center(child: codeWidget)),
          pw.Padding(
            padding: const pw.EdgeInsets.fromLTRB(4, 0, 4, 3),
            child: pw.Row(
              mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
              crossAxisAlignment: pw.CrossAxisAlignment.end,
              children: [
                pw.Text('واي فاي',
                    style: ar(6, color: PdfColors.grey700), textDirection: pw.TextDirection.rtl),
                if (hasPrice)
                  pw.Container(
                    height: 11,
                    alignment: pw.Alignment.center,
                    padding: const pw.EdgeInsets.symmetric(horizontal: 5),
                    color: PdfColors.black,
                    child: pw.Text(priceLabel,
                        style: ar(6.5, color: PdfColors.white),
                        textDirection: pw.TextDirection.rtl),
                  ),
              ],
            ),
          ),
        ],
      );
    } else if (template == 1) {
      body = pw.Column(
        children: [
          pw.Padding(
            padding: const pw.EdgeInsets.only(top: 3),
            child: pw.Text('واي فاي',
                style: ar(6, color: PdfColors.grey700), textDirection: pw.TextDirection.rtl),
          ),
          pw.Expanded(child: pw.Center(child: codeWidget)),
          pw.Padding(
            padding: const pw.EdgeInsets.fromLTRB(4, 0, 4, 4),
            child: pw.Row(
              mainAxisAlignment: pw.MainAxisAlignment.spaceBetween,
              children: [
                if (hasPrice)
                  pw.Text(sizeLabel,
                      style: ar(6.5, color: PdfColors.grey700),
                      textDirection: pw.TextDirection.rtl)
                else
                  pw.SizedBox(),
                pw.Text(hasPrice ? priceLabel : sizeLabel,
                    style: ar(6.5), textDirection: pw.TextDirection.rtl),
              ],
            ),
          ),
        ],
      );
    } else {
      body = pw.Column(
        children: [
          pw.Expanded(child: pw.Center(child: codeWidget)),
          pw.Row(
            mainAxisAlignment: pw.MainAxisAlignment.center,
            crossAxisAlignment: pw.CrossAxisAlignment.center,
            children: [
              pw.Text(sizeLabel, style: ar(7), textDirection: pw.TextDirection.rtl),
              if (hasPrice) ...[
                pw.Container(
                  width: 0.5,
                  height: 8,
                  margin: const pw.EdgeInsets.symmetric(horizontal: 5),
                  color: PdfColors.grey600,
                ),
                pw.Text(priceLabel, style: ar(7), textDirection: pw.TextDirection.rtl),
              ],
            ],
          ),
          pw.SizedBox(height: 4),
        ],
      );
    }

    return pw.Container(
      width: cardW,
      height: cardH,
      decoration: pw.BoxDecoration(border: pw.Border.all(width: 0.4, color: PdfColors.grey800)),
      padding: template == 2 ? pw.EdgeInsets.zero : const pw.EdgeInsets.symmetric(horizontal: 3),
      child: body,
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

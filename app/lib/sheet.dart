import 'dart:math' as math;

import 'package:pdf/pdf.dart';
import 'package:pdf/widgets.dart' as pw;

/// ورقة الطباعة: A4، 40 كارت، 4×10، 46×25 مم، أبيض وأسود.
/// الكارت فيه: الكود + الحجم + السعر. من غير سرعة.
/// template: 1 مرتب / 2 شريط الحجم / 3 بسيط (الافتراضي).
///
/// QR (اختياري): بيشاور على http://<عنوان الراوتر>:2080/c/<الكود>. العميل بيمسحه وهو
/// متوصل بالواي فاي وقبل ما يسجل، openNDS بيحوّله لصفحة الدخول، والكود بيوصل
/// في الرابط الأصلي (originurl) فبيتكتب في الخانة لوحده.
///
/// الدالة دي Dart عادي (مش Flutter) عشان تتحط تحت اختبار من غير بناء التطبيق:
/// الخط بيتقرأ بره وبيتبعت هنا.
Future<List<int>> buildCardsPdf({
  required List<String> codes,
  required pw.Font arabic,
  String sizeLabel = '',
  String priceLabel = '',
  int template = 3,
  int perPage = 40,
  String? portalHost,
  bool showQr = true,
}) async {
  const cardW = 46 * PdfPageFormat.mm;
  const cardH = 25 * PdfPageFormat.mm;
  const cols = 4;
  const rows = 10;

  final host = (portalHost ?? '').trim();
  final qrOn = showQr && host.isNotEmpty;
  const qrSize = 15 * PdfPageFormat.mm;

  pw.TextStyle ar(double size, {PdfColor? color}) =>
      pw.TextStyle(font: arabic, fontSize: size, color: color ?? PdfColors.black);

  pw.Widget qr(String code) => pw.BarcodeWidget(
        barcode: pw.Barcode.qrCode(errorCorrectLevel: pw.BarcodeQRCorrectionLevel.medium),
        data: 'http://$host:2080/c/$code',
        width: qrSize,
        height: qrSize,
        drawText: false,
        color: PdfColors.black,
        // منطقة سكونة حوالين الـQR — من غيرها الموبايل بيلخبط
        margin: const pw.EdgeInsets.all(1.4 * PdfPageFormat.mm),
      );

  pw.Widget card(String? code) {
    if (code == null) return pw.SizedBox(width: cardW, height: cardH);
    final hasPrice = priceLabel.trim().isNotEmpty;
    final codeWidget = pw.Text(
      code,
      style: pw.TextStyle(
        font: pw.Font.courierBold(),
        fontSize: qrOn ? 11 : (template == 3 ? 14 : 13),
        letterSpacing: qrOn ? 0.4 : 1,
      ),
      textDirection: pw.TextDirection.ltr,
    );

    pw.Widget body;
    var qrPlaced = false;
    if (template == 2) {
      final content = pw.Column(
        crossAxisAlignment: pw.CrossAxisAlignment.stretch,
        children: [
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
      // شريط الحجم بيفضل بعرض الكارت كله، والـQR جنب المحتوى تحته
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
          pw.Expanded(
            child: qrOn
                ? pw.Row(
                    crossAxisAlignment: pw.CrossAxisAlignment.center,
                    children: [pw.Expanded(child: content), qr(code)],
                  )
                : content,
          ),
        ],
      );
      qrPlaced = qrOn;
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
              pw.Text(sizeLabel, style: ar(qrOn ? 6.5 : 7), textDirection: pw.TextDirection.rtl),
              if (hasPrice) ...[
                pw.Container(
                  width: 0.5,
                  height: 8,
                  margin: const pw.EdgeInsets.symmetric(horizontal: 4),
                  color: PdfColors.grey600,
                ),
                pw.Text(priceLabel, style: ar(qrOn ? 6.5 : 7), textDirection: pw.TextDirection.rtl),
              ],
            ],
          ),
          pw.SizedBox(height: 4),
        ],
      );
    }

    if (qrOn && !qrPlaced) {
      body = pw.Row(
        crossAxisAlignment: pw.CrossAxisAlignment.center,
        children: [
          pw.Expanded(child: body),
          qr(code),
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

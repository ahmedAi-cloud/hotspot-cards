import 'dart:math' as math;

import 'package:flutter/material.dart';

/// أقل من كده بنعتبره موبايل: الأعمدة الثابتة مش بتسع، فبنستخدم التصميم المدمج
const double kNarrowWidth = 760;

bool isNarrow(BuildContext c) => MediaQuery.sizeOf(c).width < kNarrowWidth;

/// عرض آمن للنوافذ: بيصغر على الشاشة الضيقة بدل ما يفيض بره الشاشة
double dlgW(BuildContext c, double want) {
  final w = MediaQuery.sizeOf(c).width;
  // على الموبايل بنسيب هامش صغير (12) + padding النافذة (24×2)
  return math.min(want, w - (isNarrow(c) ? 72 : 48));
}

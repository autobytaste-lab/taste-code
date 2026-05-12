import 'dart:math' as math;

import 'package:flutter/material.dart';

import 'tokens.dart';

bool isAppleMobileDevice(BuildContext context) {
  final platform = Theme.of(context).platform;
  return platform == TargetPlatform.iOS;
}

bool isMobileLayout(BuildContext context) {
  final size = MediaQuery.sizeOf(context);
  final shortestSide = math.min(size.width, size.height);
  return size.width < tcMobileBreakpoint || shortestSide < 600;
}

double responsiveToolCallFontSize(BuildContext context) {
  return isMobileLayout(context)
      ? tcMobileToolCallFontSize
      : tcToolCallFontSize;
}

double responsiveToolCallDetailFontSize(BuildContext context) {
  return isMobileLayout(context)
      ? tcMobileToolCallDetailFontSize
      : tcToolCallFontSize;
}

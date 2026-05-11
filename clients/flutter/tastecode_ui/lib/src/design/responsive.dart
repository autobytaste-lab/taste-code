part of '../../main.dart';

bool _isAppleMobileDevice(BuildContext context) {
  final platform = Theme.of(context).platform;
  return platform == TargetPlatform.iOS;
}

bool _isMobileLayout(BuildContext context) {
  final size = MediaQuery.sizeOf(context);
  final shortestSide = math.min(size.width, size.height);
  return size.width < _mobileBreakpoint || shortestSide < 600;
}

double _responsiveToolCallFontSize(BuildContext context) {
  return _isMobileLayout(context) ? _mobileToolCallFontSize : _toolCallFontSize;
}

double _responsiveToolCallDetailFontSize(BuildContext context) {
  return _isMobileLayout(context)
      ? _mobileToolCallDetailFontSize
      : _toolCallFontSize;
}

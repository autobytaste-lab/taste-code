part of '../../main.dart';

class _IosStatusBanner extends StatelessWidget {
  const _IosStatusBanner({required this.text, this.error = false});

  final String text;
  final bool error;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: error ? const Color(0x22ff6b8a) : const Color(0x2283d982),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: error ? _red : _green),
      ),
      child: Text(
        text,
        style: TextStyle(color: error ? _red : _green, fontSize: 13),
      ),
    );
  }
}

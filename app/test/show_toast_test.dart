import 'package:arman_vpn/ui/widgets.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('a second toast replaces the first instead of queueing', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: Builder(
            builder: (context) => Column(
              children: [
                TextButton(
                  onPressed: () => showToast(context, 'First toast'),
                  child: const Text('First'),
                ),
                TextButton(
                  onPressed: () => showToast(context, 'Second toast'),
                  child: const Text('Second'),
                ),
              ],
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('First'));
    await tester.pumpAndSettle();
    expect(find.text('First toast'), findsOneWidget);

    // The second confirmation lands on its own action's frame: the first
    // toast is dismissed, not left queued behind its 2s duration.
    await tester.tap(find.text('Second'));
    await tester.pumpAndSettle();
    expect(find.text('First toast'), findsNothing);
    expect(find.text('Second toast'), findsOneWidget);
  });

  testWidgets('PressScale shrinks on pointer-down and returns on release', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: PressScale(child: SizedBox(width: 80, height: 80)),
        ),
      ),
    );
    double scale() =>
        tester.widget<AnimatedScale>(find.byType(AnimatedScale)).scale;

    expect(scale(), 1);
    final gesture = await tester.startGesture(const Offset(20, 20));
    await tester.pump(const Duration(milliseconds: 200));
    expect(scale(), 0.97);
    await gesture.up();
    await tester.pumpAndSettle();
    expect(scale(), 1);
  });
}

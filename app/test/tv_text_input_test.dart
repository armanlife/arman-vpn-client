import 'package:arman_vpn/core/android_core.dart';
import 'package:arman_vpn/ui/tv_text_input.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets(
    'reports text-editor focus changes and ignores read-only fields',
    (tester) async {
      final events = <bool>[];
      final first = FocusNode();
      final second = FocusNode();
      final readonly = FocusNode();
      final button = FocusNode();
      addTearDown(() {
        first.dispose();
        second.dispose();
        readonly.dispose();
        button.dispose();
      });

      await tester.pumpWidget(
        MaterialApp(
          home: TvTextInput(
            onTextEditorChanged: events.add,
            child: Scaffold(
              body: Column(
                children: [
                  TextField(focusNode: first),
                  TextField(focusNode: second),
                  TextField(focusNode: readonly, readOnly: true),
                  FilledButton(
                    focusNode: button,
                    onPressed: () {},
                    child: const Text('Submit'),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
      expect(events, isEmpty);

      first.requestFocus();
      await tester.pump();
      expect(events, [true]);

      // Moving directly to another editable field keeps the editor active.
      second.requestFocus();
      await tester.pump();
      expect(events, [true]);

      // Moving to a read-only field or button clears it.
      readonly.requestFocus();
      await tester.pump();
      expect(events, [true, false]);

      second.requestFocus();
      await tester.pump();
      expect(events, [true, false, true]);

      button.requestFocus();
      await tester.pump();
      expect(events, [true, false, true, false]);
    },
  );

  testWidgets('arrow down and up move focus between text fields and buttons', (
    tester,
  ) async {
    final first = FocusNode();
    final second = FocusNode();
    final button = FocusNode();
    addTearDown(() {
      first.dispose();
      second.dispose();
      button.dispose();
    });

    await tester.pumpWidget(
      MaterialApp(
        home: TvTextInput(
          onTextEditorChanged: (_) {},
          child: Scaffold(
            body: Column(
              children: [
                TextField(focusNode: first, autofocus: true),
                TextField(focusNode: second),
                FilledButton(
                  focusNode: button,
                  onPressed: () {},
                  child: const Text('Sign in'),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(first.hasFocus, isTrue);

    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.pump();
    expect(second.hasFocus, isTrue);

    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.pump();
    expect(button.hasFocus, isTrue);

    await tester.sendKeyEvent(LogicalKeyboardKey.arrowUp);
    await tester.pump();
    expect(second.hasFocus, isTrue);
  });

  testWidgets('select reopens keyboard on a focused text field and activates buttons', (
    tester,
  ) async {
    final field = FocusNode();
    final button = FocusNode();
    addTearDown(() {
      field.dispose();
      button.dispose();
    });
    var pressed = false;
    final calls = <String>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.textInput,
      (call) async {
        calls.add(call.method);
        return null;
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.textInput,
        null,
      ),
    );

    await tester.pumpWidget(
      MaterialApp(
        home: TvTextInput(
          onTextEditorChanged: (_) {},
          child: Scaffold(
            body: Column(
              children: [
                TextField(focusNode: field, autofocus: true),
                FilledButton(
                  focusNode: button,
                  onPressed: () => pressed = true,
                  child: const Text('Sign in'),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    calls.clear();

    await tester.sendKeyEvent(LogicalKeyboardKey.select);
    await tester.pump();
    expect(calls, contains('TextInput.show'));

    button.requestFocus();
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.select);
    await tester.pump();
    expect(pressed, isTrue);
  });

  test('AndroidCore.setTextEditor sends active flag to app/android', () async {
    const channel = MethodChannel('app/android');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final calls = <Map<String, Object?>>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      calls.add({'method': call.method, 'args': call.arguments});
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));

    await AndroidCore.setTextEditor(true);
    await AndroidCore.setTextEditor(false);
    expect(calls, [
      {
        'method': 'setTextEditor',
        'args': {'active': true},
      },
      {
        'method': 'setTextEditor',
        'args': {'active': false},
      },
    ]);
  });
}

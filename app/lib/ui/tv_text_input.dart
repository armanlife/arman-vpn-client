import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../core/android_core.dart';

/// Adapts text fields for an Android TV remote:
///
/// 1. Reports to Android ([onTextEditorChanged], by default
///    [AndroidCore.setTextEditor]) whether an editable text field holds the
///    primary focus, so `TextEditorProxyView` in `MainActivity.kt` reports
///    `onCheckIsTextEditor() == true` and keeps the TV's soft keyboard bound
///    to D-pad navigation.
/// 2. Lets up and down arrows leave a text field (Flutter keeps them inside
///    for its cursor, and a remote has no other way out; left and right still
///    move the cursor).
/// 3. Reopens the soft keyboard when the remote's OK/Select button presses an
///    already-focused text field (for example after Back dismissed it), without
///    affecting Space or Enter.
class TvTextInput extends StatefulWidget {
  const TvTextInput({
    super.key,
    required this.child,
    this.onTextEditorChanged = AndroidCore.setTextEditor,
  });

  final Widget child;
  final ValueChanged<bool> onTextEditorChanged;

  @override
  State<TvTextInput> createState() => _TvTextInputState();
}

class _TvTextInputState extends State<TvTextInput> {
  static const _shortcuts = <ShortcutActivator, Intent>{
    SingleActivator(LogicalKeyboardKey.arrowUp): DirectionalFocusIntent(
      TraversalDirection.up,
      ignoreTextFields: false,
    ),
    SingleActivator(LogicalKeyboardKey.arrowDown): DirectionalFocusIntent(
      TraversalDirection.down,
      ignoreTextFields: false,
    ),
    SingleActivator(LogicalKeyboardKey.select): PrioritizedIntents(
      orderedIntents: [_TvOpenKeyboardIntent(), ActivateIntent()],
    ),
  };

  bool _active = false;

  @override
  void initState() {
    super.initState();
    FocusManager.instance.addListener(_focusChanged);
    _focusChanged();
  }

  @override
  void dispose() {
    FocusManager.instance.removeListener(_focusChanged);
    if (_active) {
      _active = false;
      widget.onTextEditorChanged(false);
    }
    super.dispose();
  }

  void _focusChanged() {
    final active = _focusedEditable() != null;
    if (active == _active) return;
    _active = active;
    widget.onTextEditorChanged(active);
  }

  @override
  Widget build(BuildContext context) => Shortcuts(
    shortcuts: _shortcuts,
    child: Actions(
      actions: <Type, Action<Intent>>{
        _TvOpenKeyboardIntent: _TvOpenKeyboardAction(),
      },
      child: widget.child,
    ),
  );
}

EditableTextState? _focusedEditable() {
  final editable = FocusManager.instance.primaryFocus?.context
      ?.findAncestorStateOfType<EditableTextState>();
  if (editable == null || editable.widget.readOnly) return null;
  return editable;
}

class _TvOpenKeyboardIntent extends Intent {
  const _TvOpenKeyboardIntent();
}

class _TvOpenKeyboardAction extends Action<_TvOpenKeyboardIntent> {
  @override
  bool isEnabled(_TvOpenKeyboardIntent intent) => _focusedEditable() != null;

  @override
  Object? invoke(_TvOpenKeyboardIntent intent) {
    _focusedEditable()?.requestKeyboard();
    return null;
  }
}

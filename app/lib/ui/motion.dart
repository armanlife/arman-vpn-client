import 'package:material_ui/material_ui.dart';

/// Shared motion values (Emil Kowalski's design-engineering standards):
/// strong custom curves instead of the weak built-ins, and UI motion under
/// 300ms. Movement drops to zero when the system disables animations;
/// opacity/colour fades are kept (shorter) by callers.
abstract final class ArmanMotion {
  /// Entering/exiting: starts fast, feels responsive.
  static const easeOut = Cubic(0.23, 1, 0.32, 1);

  /// Moving/morphing on screen: natural acceleration/deceleration.
  static const easeInOut = Cubic(0.77, 0, 0.175, 1);

  /// iOS-like drawer/sheet curve (reserved for future sheet surfaces).
  static const easeDrawer = Cubic(0.32, 0.72, 0, 1);

  /// [d] honoured normally, zero (no movement) when animations are off.
  ///
  /// Do not drive an `AnimatedSize` duration with this: when the system
  /// toggles animations mid-frame, the new duration makes
  /// RenderAnimatedSize restart its animation during its own layout,
  /// which the framework asserts against. Constant durations there.
  static Duration scaled(BuildContext context, Duration d) =>
      MediaQuery.disableAnimationsOf(context) ? Duration.zero : d;
}

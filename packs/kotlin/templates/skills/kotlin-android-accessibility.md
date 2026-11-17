---
name: kotlin-android-accessibility
description: Build and review accessible screens in this Kotlin app - content descriptions, semantics, touch targets, font scaling, contrast, and TalkBack. Use when building or changing any screen, component, form, list, or custom control.
---

# Accessibility

Target WCAG 2.2 AA and Android's accessibility guidelines. A control TalkBack cannot reach or name is a bug.

## Rules

1. **Names.** Every icon button and meaningful image has a description ({{if has "ui" "compose"}}`contentDescription = stringResource(R.string.delete_note)`{{else}}`android:contentDescription`{{end}}); decorative images have none ({{if has "ui" "compose"}}`contentDescription = null`{{else}}`importantForAccessibility="no"`{{end}}).
2. **Semantics.** {{if has "ui" "compose"}}Use Material components, or add `Modifier.semantics { role = Role.Button }`, `toggleable`, and `stateDescription` to custom controls; merge related elements with `semantics(mergeDescendants = true)`.{{else}}Use standard widgets, or set an `AccessibilityDelegate` with the right role and state on custom views.{{end}} Headings are marked as headings.
3. **Touch targets** are at least 48 x 48 dp, with spacing between them.
4. **Text scales:** sizes in `sp`, layouts that grow with 200% font size, no truncated text, and no fixed heights around text.
5. **Contrast** at least 4.5:1 for text (3:1 for large text and icons), in light and dark themes; never convey state by color alone.
6. **Order and focus:** reading order follows the visual order; after navigation or a dialog, focus lands somewhere sensible; errors are announced ({{if has "ui" "compose"}}`liveRegion` / `error(...)` semantics{{else}}`announceForAccessibility` or `TextInputLayout.setError`{{end}}).
7. **Forms:** every field has a visible label, the right keyboard type, and autofill hints.
8. **Motion:** respect "remove animations"; no information only in an animation.

## Test

- Turn on TalkBack and use the feature with gestures only; then with Switch Access or a keyboard.
- {{if has "ui" "compose"}}Find nodes in Compose UI tests by text and content description (`onNodeWithContentDescription`), and add `enableAccessibilityChecks()` where available.{{else}}Run Espresso with `AccessibilityChecks.enable()`.{{end}}
- Check the screen at the largest font size and in dark mode.

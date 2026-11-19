---
name: kotlin-android-accessibility
description: Build and review accessible screens in this Kotlin app - content descriptions, semantics, touch targets, font scaling, contrast, and TalkBack. Use when building or changing any screen, component, form, list, or custom control.
---

# Accessibility

Target WCAG 2.2 AA and Android's accessibility guidelines. A control TalkBack cannot reach or name is a bug.

## Rules

1. **Names.** Every icon button and meaningful image has a description (`contentDescription = stringResource(R.string.delete_note)`); decorative images have none (`contentDescription = null`).
2. **Semantics.** Use Material components, or add `Modifier.semantics { role = Role.Button }`, `toggleable`, and `stateDescription` to custom controls; merge related elements with `semantics(mergeDescendants = true)`. Headings are marked as headings.
3. **Touch targets** are at least 48 x 48 dp, with spacing between them.
4. **Text scales:** sizes in `sp`, layouts that grow with 200% font size, no truncated text, and no fixed heights around text.
5. **Contrast** at least 4.5:1 for text (3:1 for large text and icons), in light and dark themes; never convey state by color alone.
6. **Order and focus:** reading order follows the visual order; after navigation or a dialog, focus lands somewhere sensible; errors are announced (`liveRegion` / `error(...)` semantics).
7. **Forms:** every field has a visible label, the right keyboard type, and autofill hints.
8. **Motion:** respect "remove animations"; no information only in an animation.

## Test

- Turn on TalkBack and use the feature with gestures only; then with Switch Access or a keyboard.
- Find nodes in Compose UI tests by text and content description (`onNodeWithContentDescription`), and add `enableAccessibilityChecks()` where available.
- Check the screen at the largest font size and in dark mode.

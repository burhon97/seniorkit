---
name: dart-flutter-accessibility
description: Build and review accessible Flutter screens - semantics labels and roles, tap targets, text scaling, contrast, and screen readers (TalkBack and VoiceOver). Use when building or changing any screen, widget, form, list, or custom control.
---

# Accessibility

Target WCAG 2.2 AA. A control TalkBack or VoiceOver cannot reach or name is a bug.

## Rules

1. **Labels.** Icon buttons have a `tooltip` (it becomes the label) or `Semantics(label: ...)`; meaningful images have `semanticLabel`; decorative ones `excludeFromSemantics: true`.
2. **Roles and state.** Use Material and Cupertino widgets, which carry semantics; custom controls wrap their content in `Semantics(button: true, toggled: ..., selected: ..., value: ...)`; headings use `Semantics(header: true)`.
3. **Grouping.** `MergeSemantics` for a row read as one item; `ExcludeSemantics` for redundant decoration.
4. **Tap targets** at least 48 x 48 logical pixels (`materialTapTargetSize`, padding).
5. **Text scaling:** no fixed heights around text; layouts reflow at 200% text scale; never clamp `TextScaler` below the user's setting.
6. **Contrast** at least 4.5:1 in light and dark themes; never convey state by color alone.
7. **Forms:** every field has a visible `labelText`, the right `keyboardType`, `autofillHints`, and errors shown in `errorText` (announced by screen readers).
8. **Focus and order:** reading and keyboard order follow the layout (`FocusTraversalGroup`, `OrderedTraversalPolicy` where needed); announce results with `SemanticsService.announce` when nothing else changes on screen.
9. **Motion:** respect `MediaQuery.disableAnimationsOf(context)`.

## Test

- Use the feature with TalkBack and VoiceOver, then at the largest text size.
- In widget tests, find by semantics (`find.bySemanticsLabel`) and check guidelines: `await expectLater(tester, meetsGuideline(androidTapTargetGuideline))`, `textContrastGuideline`, and `labeledTapTargetGuideline`.

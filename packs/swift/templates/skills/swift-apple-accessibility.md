---
name: swift-apple-accessibility
description: Build and review accessible screens in this Apple app - VoiceOver labels and traits, Dynamic Type, contrast, touch targets, and Reduce Motion. Use when building or changing any screen, control, form, list, or custom view.
---

# Accessibility

Target WCAG 2.2 AA and Apple's accessibility guidelines. A control VoiceOver cannot reach or name is a bug.

## Rules

1. **Labels.** Every icon-only button and meaningful image has a label ({{if has "ui" "swiftui"}}`Label("Delete", systemImage: "trash")` or `.accessibilityLabel(...)`{{else}}`accessibilityLabel`{{end}}); decorative images are hidden ({{if has "ui" "swiftui"}}`Image(decorative:)`, `.accessibilityHidden(true)`{{else}}`isAccessibilityElement = false`{{end}}).
2. **Traits and values.** Custom controls expose their role and state ({{if has "ui" "swiftui"}}`.accessibilityAddTraits(.isButton)`, `.accessibilityValue`, `.accessibilityAdjustableAction`{{else}}`accessibilityTraits`, `accessibilityValue`, `accessibilityIncrement()`{{end}}); headings are marked as headers.
3. **Grouping.** Combine related elements into one ({{if has "ui" "swiftui"}}`.accessibilityElement(children: .combine)`{{else}}a container element with a combined label{{end}}) so VoiceOver reads a row once.
4. **Dynamic Type:** text styles (`.font(.body)`, `UIFont.preferredFont(forTextStyle:)`), no fixed heights around text, and layouts that reflow at the largest accessibility sizes.
5. **Touch targets** at least 44 x 44 points.
6. **Contrast** at least 4.5:1 in light, dark, and Increase Contrast; never convey state by color alone.
7. **Motion:** respect Reduce Motion (`accessibilityReduceMotion`) and Reduce Transparency.
8. **Order and focus:** reading order follows the layout; after a sheet or navigation, focus lands somewhere sensible{{if has "ui" "swiftui"}} (`@AccessibilityFocusState`){{end}}; errors and results are announced.

## Test

- Use the feature with VoiceOver only, then at the largest Dynamic Type size, then with Voice Control.
- Run the Accessibility Inspector audit on each new screen.
- UI tests find elements by label or `accessibilityIdentifier`; add `try app.performAccessibilityAudit()` (Xcode 15+) to screen tests.

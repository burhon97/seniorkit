---
name: typescript-rn-accessibility
description: Make this React Native app usable with VoiceOver, TalkBack, large text, and switch control - roles, labels, focus order, touch targets, contrast, and motion (WCAG 2.2 AA). Use when building or reviewing any screen or component, or testing it with a screen reader.
---

# Accessibility

## Rules

1. **Every touchable** has an `accessibilityRole` (`button`, `link`, `checkbox`, `tab`, ...) and an `accessibilityLabel` when it has no visible text; icon buttons always do.
2. **State** goes in `accessibilityState` (`selected`, `checked`, `disabled`, `expanded`) and values in `accessibilityValue`, not in the label.
3. **Touch targets** are at least 44x44 points (use `hitSlop` for small icons), with space between them.
4. **Text scales:** no fixed heights on text containers, no `allowFontScaling={false}` on body text; layouts work at the largest system font size.
5. **Grouping and order:** group related elements (`accessible` on the container) so a row is read as one item; the reading order follows the visual order.
6. **Forms:** each input has a visible label linked to it, errors are announced (`AccessibilityInfo.announceForAccessibility` or a live region), and focus moves to the first error.
7. **Images:** meaningful images have a label; decorative ones are hidden (`accessible={false}`, `importantForAccessibility="no"`).
8. **Contrast** at least 4.5:1 for text (3:1 for large text and icons), in light and dark mode; never color alone to convey meaning.
9. **Motion:** respect Reduce Motion (`AccessibilityInfo.isReduceMotionEnabled` or Reanimated's `useReducedMotion`).
10. **Modals and sheets** move focus into them and return it when closed; custom gestures have a button alternative.

## Test it

Test with React Native Testing Library queries by role and label (`getByRole('button', { name: 'Save' })`), then manually with VoiceOver and TalkBack and at the largest text size.

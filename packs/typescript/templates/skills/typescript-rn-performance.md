---
name: typescript-rn-performance
description: Find and fix performance problems in this React Native app - slow startup, dropped frames, long lists, re-renders, images, animations, and bundle size - measured on a release build. Use when a screen is slow or janky, startup is slow, memory grows, or when reviewing UI-heavy changes.
---

# Performance

Measure first, on a **release build on a real mid-range Android device**; debug builds and simulators are much slower and mislead.

## Tools

- React DevTools Profiler (why each component rendered), the Perf Monitor (JS and UI frame rates), and Hermes sampling profiles.
- Android Studio and Xcode Instruments for native CPU, memory, and startup time.

## Rules

1. **Lists:** FlatList, SectionList, or FlashList for anything that can grow; stable `keyExtractor`, memoized `renderItem` and row components, `getItemLayout` or fixed sizes when known. Never `ScrollView` with `.map` for long lists.
2. **Re-renders:** keep state close to where it is used; pass stable callbacks (`useCallback`) and memoized values only where the Profiler shows wasted renders; split large contexts.
3. **JS thread:** no heavy work during render or gestures; move it after interactions, into a worker or native module, or onto the server.
4. **Animations** run on the UI thread with Reanimated (worklets, shared values) or `useNativeDriver: true`; gestures with react-native-gesture-handler.
5. **Images:** sized to how they are displayed, cached ({{if has "framework" "expo"}}expo-image{{else}}a caching image component{{end}}), and never full-resolution photos in lists.
6. **Startup:** Hermes on, little work before the first screen, lazy-load heavy screens and libraries, and keep the splash screen up only until the first data is ready.
7. **Memory:** remove listeners and timers on unmount, and release large images and buffers.
8. **Bundle size:** check new dependencies' size, import only what is used, and remove `console.*` from release builds.

## Done when

The before and after numbers (frame rate, render count, startup time, or memory) are measured on the same device and build, and the change shows the improvement.

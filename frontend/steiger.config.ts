import fsd from '@feature-sliced/steiger-plugin'
import { defineConfig } from 'steiger'

export default defineConfig([
  ...fsd.configs.recommended,
  {
    // The slice map is a deliberate design (SPRINT_PLAN.md §4): in the MVP most
    // widgets and features have exactly one consumer, which this rule flags as
    // "merge them". Layer and public-API rules stay on.
    rules: { 'fsd/insignificant-slice': 'off' },
  },
])

import fsd from '@feature-sliced/steiger-plugin'
import { defineConfig } from 'steiger'

export default defineConfig([
  ...fsd.configs.recommended,
  {
    // Small site: most
    // slices have exactly one consumer, which this rule flags as
    // "merge them". Layer and public-API rules stay on.
    rules: { 'fsd/insignificant-slice': 'off' },
  },
])

import fsd from '@feature-sliced/steiger-plugin'
import { defineConfig } from 'steiger'

export default defineConfig([
  ...fsd.configs.recommended,
  {
    // Empty layers are placeholders until their first slice lands (S5).
    rules: { 'fsd/insignificant-slice': 'off' },
  },
])

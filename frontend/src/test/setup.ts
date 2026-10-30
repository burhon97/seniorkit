import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'
import { resetSessionForTests } from '@/shared/api'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  resetSessionForTests()
})

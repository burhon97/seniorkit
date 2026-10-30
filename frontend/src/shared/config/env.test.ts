import { describe, expect, it } from 'vitest'
import { parseEnv } from './env'

describe('parseEnv', () => {
  it('returns typed config for valid env', () => {
    expect(parseEnv({ VITE_API_BASE_URL: 'http://localhost:8080' })).toEqual({
      apiBaseUrl: 'http://localhost:8080',
    })
  })

  it('drops a trailing slash so paths join cleanly', () => {
    expect(parseEnv({ VITE_API_BASE_URL: 'https://api.example.test/' }).apiBaseUrl).toBe('https://api.example.test')
  })

  it('names the invalid key', () => {
    expect(() => parseEnv({ VITE_API_BASE_URL: 'not a url' })).toThrow(/VITE_API_BASE_URL/)
  })
})

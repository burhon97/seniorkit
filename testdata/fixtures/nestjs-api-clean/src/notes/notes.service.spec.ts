import { describe, expect, it } from 'vitest'
import { NotesService } from './notes.service.js'

describe('NotesService', () => {
  it('lists a created note', () => {
    const service = new NotesService()
    const note = service.create('first')
    expect(service.list()).toContainEqual(note)
  })
})

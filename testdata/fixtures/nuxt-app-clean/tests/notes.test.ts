import { describe, expect, it } from 'vitest'
import { addNote, listNotes } from '../server/utils/notes'

describe('notes store', () => {
  it('lists an added note', () => {
    const note = addNote('first')
    expect(listNotes()).toContainEqual(note)
  })
})

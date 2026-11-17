export type Note = { id: string; title: string }

const notes = new Map<string, Note>()

export function listNotes(): Note[] {
  return [...notes.values()]
}

export function addNote(title: string): Note {
  const note = { id: crypto.randomUUID(), title }
  notes.set(note.id, note)
  return note
}

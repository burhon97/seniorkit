import { Injectable } from '@nestjs/common'

export type Note = { id: string; title: string }

@Injectable()
export class NotesService {
  private readonly notes = new Map<string, Note>()

  list(): Note[] {
    return [...this.notes.values()]
  }

  create(title: string): Note {
    const note = { id: crypto.randomUUID(), title }
    this.notes.set(note.id, note)
    return note
  }
}

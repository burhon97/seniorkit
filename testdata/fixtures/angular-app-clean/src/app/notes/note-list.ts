import { ChangeDetectionStrategy, Component, input } from '@angular/core'

export type Note = { id: string; title: string }

@Component({
  selector: 'app-note-list',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (notes().length === 0) {
      <p>No notes yet.</p>
    } @else {
      <ul>
        @for (note of notes(); track note.id) {
          <li>{{ note.title }}</li>
        }
      </ul>
    }
  `,
})
export class NoteList {
  readonly notes = input.required<Note[]>()
}

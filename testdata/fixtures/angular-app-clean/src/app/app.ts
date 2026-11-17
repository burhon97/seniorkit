import { ChangeDetectionStrategy, Component } from '@angular/core'
import { NoteList } from './notes/note-list'

@Component({
  selector: 'app-root',
  imports: [NoteList],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<main><h1>Notes</h1><app-note-list [notes]="[]" /></main>`,
})
export class App {}

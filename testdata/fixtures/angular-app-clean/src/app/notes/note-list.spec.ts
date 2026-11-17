import { render, screen } from '@testing-library/angular'
import { NoteList } from './note-list'

describe('NoteList', () => {
  it('shows the empty state', async () => {
    await render(NoteList, { inputs: { notes: [] } })
    expect(screen.getByText('No notes yet.')).toBeTruthy()
  })

  it('lists notes', async () => {
    await render(NoteList, { inputs: { notes: [{ id: '1', title: 'first' }] } })
    expect(screen.getByRole('listitem').textContent).toContain('first')
  })
})

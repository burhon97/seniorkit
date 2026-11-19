import { render, screen, userEvent } from '@testing-library/react-native';

import { NotesList } from '../src/features/notes/NotesList';

test('shows an empty state', async () => {
  await render(<NotesList notes={[]} onOpen={jest.fn()} />);
  expect(screen.getByText('No notes yet')).toBeOnTheScreen();
});

test('opens a note', async () => {
  const onOpen = jest.fn();
  await render(<NotesList notes={[{ id: '1', title: 'Groceries' }]} onOpen={onOpen} />);
  await userEvent.press(screen.getByRole('button', { name: 'Open Groceries' }));
  expect(onOpen).toHaveBeenCalledWith('1');
});

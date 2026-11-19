import { Stack } from 'expo-router';

import { NotesScreen } from '../src/features/notes/NotesScreen';

export default function Index() {
  return (
    <>
      <Stack.Screen options={{ title: 'Notes' }} />
      <NotesScreen />
    </>
  );
}

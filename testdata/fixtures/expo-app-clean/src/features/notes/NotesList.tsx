import { FlatList, Pressable, StyleSheet, Text } from 'react-native';

import type { Note } from './api';

type Props = { notes: Note[]; onOpen: (id: string) => void };

export function NotesList({ notes, onOpen }: Props) {
  if (notes.length === 0) return <Text style={styles.empty}>No notes yet</Text>;
  return (
    <FlatList
      data={notes}
      keyExtractor={(note) => note.id}
      renderItem={({ item }) => (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`Open ${item.title}`}
          onPress={() => onOpen(item.id)}
          style={styles.row}>
          <Text>{item.title}</Text>
        </Pressable>
      )}
    />
  );
}

const styles = StyleSheet.create({
  row: { minHeight: 44, justifyContent: 'center', paddingHorizontal: 16 },
  empty: { padding: 16 },
});

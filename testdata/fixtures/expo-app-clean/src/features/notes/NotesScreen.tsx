import { ActivityIndicator, Button, StyleSheet, Text, View } from 'react-native';

import { NotesList } from './NotesList';
import { useNotes } from './useNotes';

export function NotesScreen() {
  const { data, error, isPending, refetch } = useNotes();
  if (isPending) return <ActivityIndicator accessibilityLabel="Loading notes" />;
  if (error) {
    return (
      <View style={styles.error}>
        <Text>Could not load notes.</Text>
        <Button title="Retry" onPress={() => refetch()} />
      </View>
    );
  }
  return <NotesList notes={data} onOpen={() => {}} />;
}

const styles = StyleSheet.create({ error: { padding: 16, gap: 8 } });

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'notes_repository.dart';

final notesRepositoryProvider = Provider((ref) => NotesRepository(createDio()));

final notesProvider = FutureProvider<List<Note>>(
  (ref) => ref.watch(notesRepositoryProvider).fetchNotes(),
);

class NotesScreen extends ConsumerWidget {
  const NotesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final notes = ref.watch(notesProvider);
    return Scaffold(
      appBar: AppBar(title: const Text('Notes')),
      body: switch (notes) {
        AsyncData(:final value) when value.isEmpty => const Center(child: Text('No notes yet')),
        AsyncData(:final value) => ListView.builder(
            itemCount: value.length,
            itemBuilder: (context, i) => ListTile(key: ValueKey(value[i].id), title: Text(value[i].title)),
          ),
        AsyncError() => Center(
            child: TextButton(onPressed: () => ref.invalidate(notesProvider), child: const Text('Retry')),
          ),
        _ => const Center(child: CircularProgressIndicator()),
      },
    );
  }
}

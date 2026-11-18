import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:notes/notes/notes_repository.dart';
import 'package:notes/notes/notes_screen.dart';

void main() {
  testWidgets('shows the empty state', (tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [notesProvider.overrideWith((ref) async => <Note>[])],
        child: const MaterialApp(home: NotesScreen()),
      ),
    );
    await tester.pump();
    expect(find.text('No notes yet'), findsOneWidget);
  });
}

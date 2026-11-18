import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'notes/notes_screen.dart';

void main() => runApp(const ProviderScope(child: NotesApp()));

class NotesApp extends StatelessWidget {
  const NotesApp({super.key});

  @override
  Widget build(BuildContext context) => const MaterialApp(home: NotesScreen());
}

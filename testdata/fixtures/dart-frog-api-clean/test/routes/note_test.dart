import 'dart:io';

import 'package:dart_frog/dart_frog.dart';
import 'package:mocktail/mocktail.dart';
import 'package:notes_api/notes.dart';
import 'package:test/test.dart';

import '../../routes/notes/[id].dart' as route;

class _MockContext extends Mock implements RequestContext {}

void main() {
  test('rejects requests without a user', () async {
    final context = _MockContext();
    when(() => context.request).thenReturn(Request.get(Uri.parse('http://localhost/notes/1')));
    when(() => context.read<NotesRepository>()).thenReturn(NotesRepository());
    final response = await route.onRequest(context, '1');
    expect(response.statusCode, equals(HttpStatus.unauthorized));
  });
}

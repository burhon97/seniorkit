import 'dart:io';

import 'package:dart_frog/dart_frog.dart';
import 'package:notes_api/notes.dart';

Future<Response> onRequest(RequestContext context, String id) async {
  if (context.request.method != HttpMethod.get) {
    return Response(statusCode: HttpStatus.methodNotAllowed);
  }
  final owner = context.request.headers['x-user-id'];
  if (owner == null) return Response(statusCode: HttpStatus.unauthorized);
  final noteId = int.tryParse(id);
  if (noteId == null) return Response(statusCode: HttpStatus.badRequest);
  final note = context.read<NotesRepository>().find(noteId, owner);
  if (note == null) return Response(statusCode: HttpStatus.notFound);
  return Response.json(body: note.toJson());
}

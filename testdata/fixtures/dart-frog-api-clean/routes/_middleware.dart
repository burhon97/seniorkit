import 'package:dart_frog/dart_frog.dart';
import 'package:notes_api/notes.dart';

final _repository = NotesRepository();

Handler middleware(Handler handler) =>
    handler.use(requestLogger()).use(provider<NotesRepository>((_) => _repository));

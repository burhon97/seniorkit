class Note {
  const Note({required this.id, required this.owner, required this.title});

  final int id;
  final String owner;
  final String title;

  Map<String, Object> toJson() => {'id': id, 'title': title};
}

class NotesRepository {
  final _notes = <int, Note>{};

  Note? find(int id, String owner) {
    final note = _notes[id];
    return note != null && note.owner == owner ? note : null;
  }

  Note create(String owner, String title) {
    final note = Note(id: _notes.length + 1, owner: owner, title: title);
    _notes[note.id] = note;
    return note;
  }
}

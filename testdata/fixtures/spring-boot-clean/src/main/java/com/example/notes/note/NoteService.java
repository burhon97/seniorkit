package com.example.notes.note;

import com.example.notes.error.NotFoundException;
import com.example.notes.note.NoteDtos.CreateNote;
import com.example.notes.note.NoteDtos.NoteView;
import java.util.List;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class NoteService {
    private final NoteRepository notes;

    public NoteService(NoteRepository notes) {
        this.notes = notes;
    }

    @Transactional(readOnly = true)
    public List<NoteView> list(String owner) {
        return notes.findByOwnerOrderByIdDesc(owner).stream().map(NoteView::of).toList();
    }

    @Transactional(readOnly = true)
    public NoteView get(String owner, long id) {
        return notes.findByIdAndOwner(id, owner).map(NoteView::of)
                .orElseThrow(() -> new NotFoundException("note " + id));
    }

    @Transactional
    public NoteView create(String owner, CreateNote req) {
        return NoteView.of(notes.save(new Note(owner, req.title(), req.body())));
    }
}

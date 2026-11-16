package com.example.notes.note;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public final class NoteDtos {
    private NoteDtos() {
    }

    public record CreateNote(@NotBlank @Size(max = 200) String title, @NotBlank @Size(max = 10000) String body) {
    }

    public record NoteView(Long id, String title, String body) {
        static NoteView of(Note n) {
            return new NoteView(n.getId(), n.getTitle(), n.getBody());
        }
    }
}

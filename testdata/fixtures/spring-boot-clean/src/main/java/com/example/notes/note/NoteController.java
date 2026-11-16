package com.example.notes.note;

import com.example.notes.note.NoteDtos.CreateNote;
import com.example.notes.note.NoteDtos.NoteView;
import jakarta.validation.Valid;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/notes")
public class NoteController {
    private final NoteService service;

    public NoteController(NoteService service) {
        this.service = service;
    }

    @GetMapping
    List<NoteView> list(@AuthenticationPrincipal Jwt user) {
        return service.list(user.getSubject());
    }

    @GetMapping("/{id}")
    NoteView get(@AuthenticationPrincipal Jwt user, @PathVariable long id) {
        return service.get(user.getSubject(), id);
    }

    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    NoteView create(@AuthenticationPrincipal Jwt user, @Valid @RequestBody CreateNote req) {
        return service.create(user.getSubject(), req);
    }
}

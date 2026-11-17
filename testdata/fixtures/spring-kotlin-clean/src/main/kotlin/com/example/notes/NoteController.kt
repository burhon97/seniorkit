package com.example.notes

import jakarta.validation.Valid
import jakarta.validation.constraints.NotBlank
import jakarta.validation.constraints.Size
import org.springframework.http.HttpStatus
import org.springframework.security.core.annotation.AuthenticationPrincipal
import org.springframework.security.oauth2.jwt.Jwt
import org.springframework.transaction.annotation.Transactional
import org.springframework.stereotype.Service
import org.springframework.web.bind.annotation.*
import org.springframework.web.server.ResponseStatusException

data class CreateNoteRequest(@field:NotBlank @field:Size(max = 200) val title: String)
data class NoteResponse(val id: Long, val title: String)

@Service
class NoteService(private val notes: NoteRepository) {
    @Transactional
    fun create(owner: String, req: CreateNoteRequest): NoteResponse {
        val note = notes.save(Note(ownerId = owner, title = req.title))
        return NoteResponse(note.id ?: error("no id"), note.title)
    }

    @Transactional(readOnly = true)
    fun get(owner: String, id: Long): NoteResponse =
        notes.findByIdAndOwnerId(id, owner)?.let { NoteResponse(it.id ?: id, it.title) }
            ?: throw ResponseStatusException(HttpStatus.NOT_FOUND)
}

@RestController
@RequestMapping("/api/notes")
class NoteController(private val service: NoteService) {
    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    fun create(@AuthenticationPrincipal jwt: Jwt, @Valid @RequestBody req: CreateNoteRequest) = service.create(jwt.subject, req)

    @GetMapping("/{id}")
    fun get(@AuthenticationPrincipal jwt: Jwt, @PathVariable id: Long) = service.get(jwt.subject, id)
}

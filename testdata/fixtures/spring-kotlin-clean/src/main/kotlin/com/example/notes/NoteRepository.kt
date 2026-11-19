package com.example.notes

import org.springframework.data.jpa.repository.JpaRepository

interface NoteRepository : JpaRepository<Note, Long> {
    fun findByIdAndOwnerId(id: Long, ownerId: String): Note?
}

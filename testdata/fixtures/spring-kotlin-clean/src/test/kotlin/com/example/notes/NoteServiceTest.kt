package com.example.notes

import io.mockk.every
import io.mockk.mockk
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import org.springframework.web.server.ResponseStatusException

class NoteServiceTest {
    private val repo = mockk<NoteRepository>()

    @Test
    fun `hides another user's note`() {
        every { repo.findByIdAndOwnerId(1, "bob") } returns null
        assertThrows<ResponseStatusException> { NoteService(repo).get("bob", 1) }
    }
}

package com.example.notes

import com.example.notes.data.Note
import com.example.notes.data.NotesRepository
import com.example.notes.ui.NotesViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

private class FakeRepository : NotesRepository {
    override val notes = MutableStateFlow<List<Note>>(emptyList())
    override suspend fun add(title: String) { notes.value = notes.value + Note(1, title) }
}

class NotesViewModelTest {
    @Test
    fun `ignores a blank title`() = runTest {
        val repo = FakeRepository()
        NotesViewModel(repo).add("  ")
        assertEquals(emptyList<Note>(), repo.notes.value)
    }
}

package com.example.notes.data

import kotlinx.coroutines.flow.Flow

data class Note(val id: Long, val title: String)

interface NotesRepository {
    val notes: Flow<List<Note>>
    suspend fun add(title: String)
}

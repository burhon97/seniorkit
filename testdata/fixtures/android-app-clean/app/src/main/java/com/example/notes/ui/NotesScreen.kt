package com.example.notes.ui

import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle

@Composable
fun NotesRoute(viewModel: NotesViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    NotesScreen(state)
}

@Composable
fun NotesScreen(state: NotesUiState) {
    when (state) {
        NotesUiState.Loading -> CircularProgressIndicator()
        is NotesUiState.Content -> LazyColumn {
            items(state.notes, key = { it.id }) { Text(it.title) }
        }
    }
}

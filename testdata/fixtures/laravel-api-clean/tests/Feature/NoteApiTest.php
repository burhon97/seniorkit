<?php

use App\Models\Note;
use App\Models\User;

it('rejects a note without a title', function (): void {
    $this->actingAs(User::factory()->create())
        ->postJson('/api/notes', ['body' => 'x'])
        ->assertStatus(422)
        ->assertJsonValidationErrors(['title']);
});

it('hides another user\'s note', function (): void {
    $note = Note::factory()->create();

    $this->actingAs(User::factory()->create())
        ->getJson("/api/notes/{$note->id}")
        ->assertForbidden();
});

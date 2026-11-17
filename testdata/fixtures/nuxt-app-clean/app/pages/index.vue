<script setup lang="ts">
const { data: notes, error, refresh } = await useFetch('/api/notes', { key: 'notes' })
</script>

<template>
  <h1>Notes</h1>
  <p v-if="error" role="alert">Could not load notes. <button type="button" @click="refresh()">Retry</button></p>
  <NoteList v-else :notes="notes ?? []" />
</template>

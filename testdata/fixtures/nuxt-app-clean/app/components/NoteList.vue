<script setup lang="ts">
defineProps<{ notes: { id: string; title: string }[] }>()
</script>

<template>
  <p v-if="notes.length === 0">No notes yet.</p>
  <ul v-else>
    <li v-for="note in notes" :key="note.id">{{ note.title }}</li>
  </ul>
</template>

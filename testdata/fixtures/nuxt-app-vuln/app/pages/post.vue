<script setup lang="ts">
const { data: post } = await useFetch('/api/post')
</script>

<template>
  <article v-html="post?.body" />
</template>

<script lang="ts">
  type Props = { notes: { id: string; title: string }[] }
  let { notes }: Props = $props()
</script>

{#if notes.length === 0}
  <p>No notes yet.</p>
{:else}
  <ul>
    {#each notes as note (note.id)}
      <li>{note.title}</li>
    {/each}
  </ul>
{/if}

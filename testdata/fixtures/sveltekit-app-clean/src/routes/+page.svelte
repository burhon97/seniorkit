<script lang="ts">
  import NoteList from '$lib/components/NoteList.svelte'

  let { data } = $props()
</script>

<h1>Notes</h1>
<NoteList notes={data.notes} />

import { z } from 'zod';

import { getToken } from '../../lib/session';

const API_URL = process.env.EXPO_PUBLIC_API_URL ?? 'https://api.example.com';

const NoteSchema = z.object({ id: z.string(), title: z.string() });
const NotesSchema = z.array(NoteSchema);

export type Note = z.infer<typeof NoteSchema>;

export async function fetchNotes(signal?: AbortSignal): Promise<Note[]> {
  const token = await getToken();
  const res = await fetch(`${API_URL}/notes`, {
    signal,
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });
  if (!res.ok) throw new Error(`Request failed: ${res.status}`);
  return NotesSchema.parse(await res.json());
}

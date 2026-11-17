import { error, json } from '@sveltejs/kit'
import { z } from 'zod'
import { addNote, listNotes } from '$lib/server/notes'
import type { RequestHandler } from './$types'

const createNote = z.object({ title: z.string().trim().min(1).max(200) })

export const GET: RequestHandler = () => json(listNotes())

export const POST: RequestHandler = async ({ request }) => {
  const parsed = createNote.safeParse(await request.json())
  if (!parsed.success) error(400, 'invalid request')
  return json(addNote(parsed.data.title), { status: 201 })
}

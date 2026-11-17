import { z } from 'zod'

const createNote = z.object({ title: z.string().trim().min(1).max(200) })

export default defineEventHandler(async (event) => {
  const { title } = await readValidatedBody(event, createNote.parse)
  setResponseStatus(event, 201)
  return addNote(title)
})

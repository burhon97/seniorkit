import { z } from 'zod'
import { db } from '@/lib/db'

const createUser = z.object({
  email: z.email(),
  name: z.string().min(1).max(100),
})

export async function POST(request: Request) {
  const parsed = createUser.safeParse(await request.json())
  if (!parsed.success) {
    return Response.json({ error: 'invalid input' }, { status: 400 })
  }
  const user = await db.user.create({ data: parsed.data })
  return Response.json({ id: user.id }, { status: 201 })
}

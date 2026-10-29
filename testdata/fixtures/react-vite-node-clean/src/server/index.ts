import express from 'express'
import helmet from 'helmet'
import { drizzle } from 'drizzle-orm/node-postgres'
import { z } from 'zod'
import { todos } from '../db/schema'

const db = drizzle(process.env.DATABASE_URL ?? '')
const app = express()
app.use(helmet())
app.use(express.json({ limit: '100kb' }))

const createTodo = z.object({ title: z.string().min(1).max(200) })

app.post('/api/todos', async (req, res) => {
  const parsed = createTodo.safeParse(req.body)
  if (!parsed.success) {
    res.status(400).json({ error: 'invalid input' })
    return
  }
  const [row] = await db.insert(todos).values(parsed.data).returning({ id: todos.id })
  res.status(201).json(row)
})

app.listen(Number(process.env.PORT ?? 3000))

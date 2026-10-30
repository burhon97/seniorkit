import { Router } from 'express'
import jwt from 'jsonwebtoken'
import { pool } from '../db'

export const users = Router()

users.get('/:id', async (req, res) => {
  const result = await pool.query(`SELECT * FROM users WHERE id = ${req.params.id}`)
  res.json(result.rows)
})

users.post('/login', async (req, res) => {
  const { username } = req.body
  const token = jwt.sign({ sub: username }, process.env.JWT_KEY ?? '')
  res.cookie('token', token)
  res.json({ ok: true })
})

users.get('/me', (req, res) => {
  const claims = jwt.verify(req.cookies.token, process.env.JWT_KEY ?? '', { algorithms: ['none', 'HS256'] })
  res.json(claims)
})

users.post('/calc', (req, res) => {
  const fn = new Function('return ' + String(req.query.expr))
  res.json({ result: fn() })
})

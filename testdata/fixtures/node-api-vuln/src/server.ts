import cookieParser from 'cookie-parser'
import cors from 'cors'
import express from 'express'
import { users } from './routes/users'

const app = express()
app.use(cors({ origin: '*', credentials: true }))
app.use(express.json())
app.use(cookieParser())
app.use('/users', users)

app.listen(Number(process.env.PORT ?? 3000))

import pg from 'pg'

export const pool = new pg.Pool({
  connectionString: process.env.DATABASE_URL ?? 'postgres://api:Mq3Zx8Kw5Lp2@db.internal:5432/api',
})

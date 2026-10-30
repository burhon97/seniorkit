import jwt from 'jsonwebtoken'
import { cookies } from 'next/headers'

export async function login(userId: string) {
  const token = jwt.sign({ sub: userId }, 'dev-secret-123')
  ;(await cookies()).set('session', token)
  return token
}

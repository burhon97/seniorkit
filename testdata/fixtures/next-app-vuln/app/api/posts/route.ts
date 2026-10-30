import { prisma } from '@/lib/db'

export async function POST(request: Request) {
  const body = await request.json()
  const posts = await prisma.$queryRawUnsafe(`SELECT * FROM posts WHERE author = '${body.author}'`)
  return Response.json(posts)
}

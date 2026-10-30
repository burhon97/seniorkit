import { prisma } from '@/lib/db'

export default async function Post({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params
  const post = await prisma.post.findUnique({ where: { id } })
  return <article dangerouslySetInnerHTML={{ __html: post?.body ?? '' }} />
}

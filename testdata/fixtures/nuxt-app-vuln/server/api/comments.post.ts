export default defineEventHandler(async (event) => {
  const body = await readBody(event)
  setCookie(event, 'last-comment', String(body.id))
  return { ok: true, text: body.text }
})

import { z } from 'zod'

const problemSchema = z.object({
  title: z.string().optional(),
  status: z.number().optional(),
  detail: z.string().optional(),
  errors: z.array(z.object({ field: z.string(), message: z.string() })).optional(),
})

export type FieldProblem = { field: string; message: string }

/** A failed API call, carrying the RFC 9457 problem the server sent (if any). */
export class ApiError extends Error {
  readonly status: number
  readonly fields: FieldProblem[]

  constructor(status: number, message: string, fields: FieldProblem[] = []) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.fields = fields
  }
}

function toApiError(response: Response, body: unknown): ApiError {
  const problem = problemSchema.safeParse(body)
  const p = problem.success ? problem.data : {}
  const message = p.detail ?? p.title ?? (response.statusText || `Request failed (${String(response.status)})`)
  return new ApiError(response.status, message, p.errors ?? [])
}

type Result<D> = { data?: D; error?: unknown; response: Response }

/** Returns the body of a successful response, or throws an ApiError. */
export function unwrap<D>(result: Result<D>): D {
  if (!result.response.ok || result.data === undefined) {
    throw toApiError(result.response, result.error)
  }
  return result.data
}

/** For responses without a body (204): throws an ApiError unless the call succeeded. */
export function expectOk(result: Result<unknown>): void {
  if (!result.response.ok) {
    throw toApiError(result.response, result.error)
  }
}

export function isApiError(err: unknown, status?: number): err is ApiError {
  return err instanceof ApiError && (status === undefined || err.status === status)
}

/** A message that is safe and useful to show the user. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 429) return 'Too many requests. Wait a minute and try again.'
    if (err.status >= 500) return 'Something went wrong on our side. Try again in a moment.'
    return err.message
  }
  if (err instanceof TypeError) return 'Cannot reach the SeniorKit API. Check your connection.'
  return 'Something went wrong. Try again.'
}

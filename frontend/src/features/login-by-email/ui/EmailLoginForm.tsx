import { useMutation } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { z } from 'zod'
import { api, errorMessage, isApiError, startSession, unwrap } from '@/shared/api'
import { Alert, Button, Input } from '@/shared/ui'

type Mode = 'login' | 'register'

const formSchema = (mode: Mode) =>
  z.object({
    email: z.email('Enter a valid email address.').max(254, 'That email is too long.'),
    password:
      mode === 'register'
        ? z.string().min(12, 'Use at least 12 characters.').max(128, 'Use at most 128 characters.')
        : z.string().min(1, 'Enter your password.').max(128, 'Use at most 128 characters.'),
  })

type Fields = { email?: string | undefined; password?: string | undefined }

/** Email and password sign-in, or account creation. Calls onSuccess once signed in. */
export function EmailLoginForm({ onSuccess }: { onSuccess: () => void }) {
  const [mode, setMode] = useState<Mode>('login')
  const [fieldErrors, setFieldErrors] = useState<Fields>({})

  const mutation = useMutation({
    mutationFn: async (body: { email: string; password: string }) => {
      const path = mode === 'login' ? '/v1/auth/login' : '/v1/auth/register'
      return unwrap(await api.POST(path, { body }))
    },
    onSuccess: (session) => {
      startSession(session)
      onSuccess()
    },
    onError: (err) => {
      if (isApiError(err) && err.fields.length > 0) {
        const byField: Fields = {}
        for (const f of err.fields) {
          if (f.field.endsWith('email')) byField.email = 'Enter a valid email address.'
          if (f.field.endsWith('password')) byField.password = f.message
        }
        setFieldErrors(byField)
      }
    },
  })

  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const parsed = formSchema(mode).safeParse({ email: data.get('email'), password: data.get('password') })
    if (!parsed.success) {
      const flat = z.flattenError(parsed.error).fieldErrors
      setFieldErrors({ email: flat.email?.[0], password: flat.password?.[0] })
      return
    }
    setFieldErrors({})
    mutation.mutate(parsed.data)
  }

  const switchMode = () => {
    setMode(mode === 'login' ? 'register' : 'login')
    setFieldErrors({})
    mutation.reset()
  }

  const formError = mutation.error && !(isApiError(mutation.error) && mutation.error.fields.length > 0) ? errorMessage(mutation.error) : null

  return (
    <form onSubmit={submit} noValidate aria-label={mode === 'login' ? 'Sign in with email' : 'Create an account'}>
      {formError && <Alert tone="error">{formError}</Alert>}
      <Input label="Email" name="email" type="email" autoComplete="email" required error={fieldErrors.email} />
      <Input
        label="Password"
        name="password"
        type="password"
        autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
        required
        {...(mode === 'register' ? { hint: 'At least 12 characters.' } : {})}
        error={fieldErrors.password}
      />
      <Button type="submit" busy={mutation.isPending} className="sk-login__submit">
        {mode === 'login' ? 'Sign in' : 'Create account'}
      </Button>
      <p className="sk-muted sk-login__switch">
        {mode === 'login' ? 'New to SeniorKit?' : 'Already have an account?'}{' '}
        <Button variant="ghost" onClick={switchMode}>
          {mode === 'login' ? 'Create an account' : 'Sign in instead'}
        </Button>
      </p>
    </form>
  )
}

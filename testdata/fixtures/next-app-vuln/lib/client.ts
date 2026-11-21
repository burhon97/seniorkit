// Planted: the session token in web storage, a plain-HTTP API, and a predictable token.
export async function signIn(email: string, password: string) {
  const res = await fetch('http://api.shop-example.com/login', { method: 'POST', body: JSON.stringify({ email, password }) })
  const { token } = await res.json()
  localStorage.setItem('auth_token', token)
}

export function resetToken() {
  const resetToken = Math.random().toString(36).slice(2)
  return resetToken
}

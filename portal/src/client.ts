export type Input = Record<string, unknown>
// Sign-in errors come from better-auth by code; these say the same in the portal's words.
const messages: Record<string, string> = {
  EMAIL_NOT_VERIFIED: 'Verify your email first. We’ve sent you a new verification link.',
  INVALID_EMAIL_OR_PASSWORD: 'That email and password don’t match. Try again or reset your password.',
  INVALID_TOKEN: 'This link has expired. Request a new one.',
}
export async function request<T = unknown>(path: string, body?: Input): Promise<T> {
  if (import.meta.env?.DEV && import.meta.env?.VITE_LIVE_API !== 'true') {
    return (await import('./demo')).demo(path, body) as Promise<T>
  }
  const response = await fetch('/api' + path, {
    method: body ? 'POST' : 'GET',
    credentials: 'same-origin',
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
  })
  const data = await response.json().catch(() => null)
  // The status goes with the error, so a screen can tell a refusal (4xx) from an outage it can retry.
  if (!response.ok || data === null)
    throw Object.assign(
      Error(messages[data?.code] || data?.message || 'The service is unavailable. Please try again.'),
      { status: response.status },
    )
  return data as T
}
export const preview = import.meta.env?.DEV && import.meta.env?.VITE_LIVE_API !== 'true'

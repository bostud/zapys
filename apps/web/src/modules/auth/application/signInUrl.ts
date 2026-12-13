// Sign-in is a full-page navigation to the API, which redirects to Google.
// returnTo is where the browser lands afterwards; the API accepts only
// same-portal paths and falls back to "/" for anything else.
export function signInUrl(returnTo: string): string {
  return `/api/auth/google/start?returnTo=${encodeURIComponent(returnTo)}`
}

/**
 * A portal path that is safe to navigate to, else "/". Mirrors the API's
 * check: absolute same-origin path, no scheme-relative or backslash tricks,
 * never the API or the sign-in page itself.
 */
export function safeReturnTo(raw: string | null | undefined): string {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//')) return '/'
  // eslint-disable-next-line no-control-regex
  if (/[\\\u0000-\u001f\u007f]/.test(raw)) return '/'
  const path = raw.split(/[?#]/, 1)[0] ?? ''
  if (path === '/api' || path.startsWith('/api/')) return '/'
  if (path === '/sign-in') return '/'
  return raw
}

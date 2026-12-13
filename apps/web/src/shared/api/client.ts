// Same-origin JSON client for the API. Every module's fetch adapter goes
// through it, so the API's error format and an expired session (401) are
// handled in one place.

export type FieldError = { field: string; code: string }

/** An error response from the API: {"error":{"code","message","fields"?}}. */
export class ApiError extends Error {
  override name = 'ApiError'
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: FieldError[] = [],
    /** The whole error object, for codes that carry more (e.g. the id of a duplicate). */
    readonly details: Record<string, unknown> = {},
  ) {
    super(message)
  }
}

/** 401: there is no valid session. */
export class UnauthenticatedError extends ApiError {
  override name = 'UnauthenticatedError'
}

/** The request never reached the API (offline, DNS, timeout). */
export class NetworkError extends Error {
  override name = 'NetworkError'
}

const unauthenticated = new EventTarget()

/** Subscribes to "a request got 401"; returns the unsubscribe function. */
export function onUnauthenticated(listener: () => void): () => void {
  unauthenticated.addEventListener('unauthenticated', listener)
  return () => unauthenticated.removeEventListener('unauthenticated', listener)
}

type Options = Omit<RequestInit, 'body'> & { json?: unknown; timeoutMs?: number }

const DEFAULT_TIMEOUT_MS = 15_000

export async function apiFetch<T = unknown>(path: string, options: Options = {}): Promise<T> {
  const { json, timeoutMs = DEFAULT_TIMEOUT_MS, headers, ...init } = options
  let res: Response
  try {
    res = await fetch(new URL(path, window.location.origin), {
      ...init,
      credentials: 'same-origin',
      cache: 'no-store',
      signal: init.signal ?? AbortSignal.timeout(timeoutMs),
      headers: {
        Accept: 'application/json',
        ...(json !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...headers,
      },
      body: json !== undefined ? JSON.stringify(json) : undefined,
    })
  } catch (err) {
    throw new NetworkError(err instanceof Error ? err.message : String(err))
  }

  if (res.status === 204) return undefined as T
  const body: unknown = await res.json().catch(() => undefined)
  if (res.ok) return body as T

  const error = (
    body as
      | {
          error?: { code?: string; message?: string; fields?: FieldError[] } & Record<
            string,
            unknown
          >
        }
      | undefined
  )?.error
  const code = error?.code ?? `http_${res.status}`
  const message = error?.message ?? res.statusText
  if (res.status === 401) {
    unauthenticated.dispatchEvent(new Event('unauthenticated'))
    throw new UnauthenticatedError(401, code, message)
  }
  throw new ApiError(res.status, code, message, error?.fields ?? [], error ?? {})
}

import { ApiError } from './client'

/** field → error code of a 422 validation_failed response; null for any other error. */
export function fieldErrorCodes(err: unknown): Record<string, string> | null {
  if (!(err instanceof ApiError) || err.status !== 422) return null
  return Object.fromEntries(err.fields.map((f) => [f.field, f.code]))
}

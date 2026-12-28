// Page numbers of lists in the page address: from 1, the first one left out.

export function pageParam(params: URLSearchParams, key: string): number {
  const text = params.get(key) ?? ''
  return /^[1-9]\d{0,5}$/.test(text) ? Number(text) : 1
}

export function withPage(params: URLSearchParams, key: string, page: number): URLSearchParams {
  const next = new URLSearchParams(params)
  if (page > 1) next.set(key, String(page))
  else next.delete(key)
  return next
}

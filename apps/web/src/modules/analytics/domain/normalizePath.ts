// The path analytics may see (usage-analytics spec): record IDs become ":id",
// and the query and hash (search text, filters) never leave the portal.

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const NUMBER = /^\d+$/

export function normalizePath(path: string): string {
  const pathname = path.split(/[?#]/, 1)[0] ?? ''
  return pathname
    .split('/')
    .map((segment) => (UUID.test(segment) || NUMBER.test(segment) ? ':id' : segment))
    .join('/')
}

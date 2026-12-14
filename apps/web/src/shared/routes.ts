// The workspace lives under one prefix; the portal root "/" is the service
// page. Every in-app link is built here so the prefix changes in one place.
export const SERVICE = '/service'

export function servicePath(path = ''): string {
  return SERVICE + path
}

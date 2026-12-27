// Sign-in is a full-page trip through Google, so React state is lost on the
// way. A marker in sessionStorage survives it and tells the returning page to
// send «login» once; a reload with a live session has no marker (design §5).

const KEY = 'zapys.analytics.login-pending'

export function markLoginPending() {
  try {
    sessionStorage.setItem(KEY, '1')
  } catch {
    // Storage unavailable: this sign-in is not counted.
  }
}

/** True once after markLoginPending; the marker is gone afterwards. */
export function takeLoginPending(): boolean {
  try {
    const pending = sessionStorage.getItem(KEY) !== null
    sessionStorage.removeItem(KEY)
    return pending
  } catch {
    return false
  }
}

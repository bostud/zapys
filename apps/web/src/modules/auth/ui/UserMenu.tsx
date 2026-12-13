import { useState } from 'react'
import { useAuth, useAuthState } from './authContext'

function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

/** The signed-in user's name, avatar and sign-out; nothing without a session. */
export function UserMenu() {
  const state = useAuthState()
  if (state.kind !== 'signedIn') return null
  return <SignedInMenu />
}

function SignedInMenu() {
  const { user, signOut } = useAuth()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)

  const onSignOut = () => {
    setBusy(true)
    setFailed(false)
    signOut().catch(() => {
      setBusy(false)
      setFailed(true)
    })
  }

  return (
    <div className="user-menu">
      {user.avatarUrl ? (
        // The name is shown next to it, so the image is decorative.
        <img
          className="user-menu__avatar"
          src={user.avatarUrl}
          alt=""
          referrerPolicy="no-referrer"
        />
      ) : (
        <span className="user-menu__avatar user-menu__avatar--initials" aria-hidden="true">
          {initials(user.name)}
        </span>
      )}
      <span className="user-menu__name">{user.name}</span>
      <button type="button" onClick={onSignOut} disabled={busy}>
        Вийти
      </button>
      {failed && (
        <p role="alert" className="user-menu__error">
          Не вдалося вийти. Перевірте з'єднання і спробуйте знову.
        </p>
      )}
    </div>
  )
}

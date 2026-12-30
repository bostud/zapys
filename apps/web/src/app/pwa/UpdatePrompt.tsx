import { useRegisterSW } from 'virtual:pwa-register/react'

// Shown when a new service worker is waiting. Nothing changes until the user
// chooses "Оновити" (web-pwa-shell spec: controlled update).
export function UpdatePrompt() {
  const {
    needRefresh: [needRefresh, setNeedRefresh],
    updateServiceWorker,
  } = useRegisterSW()

  if (!needRefresh) return null

  return (
    <div role="alert" className="update-prompt">
      <span>Доступна нова версія</span>
      <button type="button" className="btn" onClick={() => void updateServiceWorker(true)}>
        Оновити
      </button>
      <button type="button" className="btn" onClick={() => setNeedRefresh(false)}>
        Пізніше
      </button>
    </div>
  )
}

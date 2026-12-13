import { useEffect, useState } from 'react'
import { checkConnection } from '../application/checkConnection'
import type { HealthApi } from '../application/ports'
import { type ConnectionStatus, statusLabel } from '../domain/status'

type Props = { api: HealthApi }

export function ConnectionIndicator({ api }: Props) {
  const [status, setStatus] = useState<ConnectionStatus>('checking')

  useEffect(() => {
    let active = true
    const recheck = () => {
      void checkConnection(api).then((s) => {
        if (active) setStatus(s)
      })
    }
    const goOffline = () => setStatus('offline')

    recheck()
    window.addEventListener('online', recheck)
    window.addEventListener('offline', goOffline)
    return () => {
      active = false
      window.removeEventListener('online', recheck)
      window.removeEventListener('offline', goOffline)
    }
  }, [api])

  return (
    <p
      role="status"
      aria-live="polite"
      data-status={status}
      className={`connection connection--${status}`}
    >
      {statusLabel[status]}
    </p>
  )
}

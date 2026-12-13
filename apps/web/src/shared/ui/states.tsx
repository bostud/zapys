import type { ReactNode } from 'react'

export function Loading() {
  return (
    <p className="state state--loading" aria-busy="true">
      Завантаження…
    </p>
  )
}

export function Offline({ onRetry }: { onRetry: () => void }) {
  return (
    <section className="state state--offline">
      <h2>Немає з'єднання</h2>
      <p>Дані з'являться, щойно з'єднання відновиться.</p>
      <button type="button" onClick={onRetry}>
        Повторити
      </button>
    </section>
  )
}

export function ErrorState({ onRetry }: { onRetry: () => void }) {
  return (
    <section className="state state--error" role="alert">
      <h2>Не вдалося завантажити дані</h2>
      <p>Сталася помилка на сервері. Спробуйте ще раз.</p>
      <button type="button" onClick={onRetry}>
        Повторити
      </button>
    </section>
  )
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="state state--empty">{children}</p>
}

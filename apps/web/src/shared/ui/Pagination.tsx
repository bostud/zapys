import { useEffect } from 'react'

type Props = {
  label: string
  /** The shown page, from 1, and the total it was loaded with. */
  page: number
  pageSize: number
  total: number
  /** `replace`: the page does not exist, so it should not stay in the history. */
  onSelect: (page: number, options?: { replace: boolean }) => void
}

/** «21–40 із 57» with the previous and next page; a page past the end leads to the last one. */
export function Pagination({ label, page, pageSize, total, onSelect }: Props) {
  const pages = Math.ceil(total / pageSize)
  const beyond = total > 0 && page > pages
  useEffect(() => {
    if (beyond) onSelect(pages, { replace: true })
    // Once per missing page, whatever callback the parent passes meanwhile.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [beyond, pages])

  if (total === 0 || beyond) return null
  return (
    <nav className="pagination" aria-label={label}>
      {pages > 1 && (
        <button type="button" disabled={page <= 1} onClick={() => onSelect(page - 1)}>
          Попередня
        </button>
      )}
      <span className="pagination__position" aria-live="polite">
        {(page - 1) * pageSize + 1}–{Math.min(page * pageSize, total)} із {total}
      </span>
      {pages > 1 && (
        <button type="button" disabled={page >= pages} onClick={() => onSelect(page + 1)}>
          Наступна
        </button>
      )}
    </nav>
  )
}

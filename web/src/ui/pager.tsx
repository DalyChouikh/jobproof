import { Action, Glide, useNarrow } from './parts'

const around = 1

/** The first and the last page, and those around this one. A gap is undefined. */
function near(page: number, pages: number): (number | undefined)[] {
  const shown = [...Array(pages).keys()].filter(
    other => other === 0 || other === pages - 1 || Math.abs(other - page) <= around,
  )
  return shown.flatMap((other, nth) => (nth && other - shown[nth - 1]! > 1 ? [undefined, other] : [other]))
}

interface PagerProps {
  page: number
  pages: number
  /** Also for one page, so that nothing moves when a search finds less. */
  always?: boolean
  onTurn: (page: number) => void
}

export function Pager({ page, pages, always, onTurn }: PagerProps) {
  const narrow = useNarrow()
  if (pages < 2 && !always) return null
  return (
    <nav className="pager glides" aria-label="Pages">
      <Glide />
      <Action flat icon="back" label="Page before" disabled={!page} onClick={() => onTurn(page - 1)} />
      {narrow ? (
        <span>
          {page + 1} of {pages}
        </span>
      ) : (
        near(page, pages).map((other, nth) =>
          other === undefined ? (
            <span key={`gap-${nth}`}>…</span>
          ) : (
            <button
              type="button"
              className="bare round"
              key={other}
              aria-label={`Page ${other + 1}`}
              aria-current={other === page ? 'page' : undefined}
              onClick={() => onTurn(other)}
            >
              {other + 1}
            </button>
          ),
        )
      )}
      <Action flat icon="next" label="Next page" disabled={page >= pages - 1} onClick={() => onTurn(page + 1)} />
    </nav>
  )
}

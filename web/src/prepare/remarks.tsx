import type { Finding, Proof, Tip } from '../api'
import { OutLink } from '../ui/link'
import { Mark } from '../ui/marks'
import { Action } from '../ui/parts'

interface RemarkProps {
  remark: Finding & { canConfirm?: boolean }
  /** Goes to its words in the text. */
  onShow?: () => void
  onTrue?: () => void
}

/** What the check found in a text. */
export function Remark({ remark: { fix, words, why, guide, link, canConfirm }, onShow, onTrue }: RemarkProps) {
  const content = (
    <>
      <Mark of={fix ? 'ask_first' : 'dot'} />
      <span className="words">
        {words && <b>{words}</b>}
        <span>{why}</span>
      </span>
    </>
  )
  return (
    <div className="remark">
      {onShow ? (
        <button type="button" className="check" onClick={onShow}>
          {content}
        </button>
      ) : (
        <div className="check">{content}</div>
      )}
      {canConfirm && onTrue && (
        <Action flat onClick={onTrue}>
          That’s true
        </Action>
      )}
      {link && (
        <p>
          <OutLink to={link}>{guide}</OutLink>
        </p>
      )}
    </div>
  )
}

export const Tips = ({ tips }: { tips: Tip[] }) => (
  <ul className="facts">
    {tips.map(({ say, guide, link }) => (
      <li key={say}>
        {say}
        <span>
          <OutLink to={link}>{guide}</OutLink>
        </span>
      </li>
    ))}
  </ul>
)

export const Proofs = ({ by, proofs }: { by?: string; proofs: Proof[] }) => (
  <>
    <p>As {by} wrote it, before your own changes.</p>
    <ul className="facts">
      {proofs.map(({ sentence, from }, index) => (
        <li key={index}>
          <b>{sentence}</b>
          {from.length ? from.map(source => <span key={source}>{source}</span>) : <span>Nothing you told me</span>}
        </li>
      ))}
    </ul>
  </>
)

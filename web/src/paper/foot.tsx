import { motion } from 'motion/react'
import { useRef, useState } from 'react'
import type { Job } from '../api'
import { Icon } from '../ui/icon'
import { Mark, verdicts } from '../ui/marks'
import { Action, Glass, Glide } from '../ui/parts'
import { JobActions } from './actions'
import { Checks, Verdict } from './checks'
import type { Part } from './more'
import { aboutQuote, type Proofs } from './proofs'

const pull = 32

function Steps({ job, proofs: { quotes, shown, show } }: { job: Job; proofs: Proofs }) {
  const at = quotes.indexOf(shown!)
  return (
    <div className="steps glides" role="group" aria-label="Proof">
      <Glide />
      <Action flat icon="up" label="Proof before" disabled={at < 1} onClick={() => show(quotes[at - 1]!)} />
      <span aria-live="polite">
        <b>{aboutQuote(job, shown!)}</b> {at + 1} of {quotes.length}
      </span>
      <Action
        flat
        icon="down"
        label="Next proof"
        disabled={at >= quotes.length - 1}
        onClick={() => show(quotes[at + 1]!)}
      />
    </div>
  )
}

interface FootProps {
  job: Job
  proofs: Proofs
  parts: Part[]
  onJump: (part: Part) => void
}

export function Foot({ job, proofs, parts, onJump }: FootProps) {
  const [open, setOpen] = useState(false)
  const pulled = useRef(false)
  const folded: Proofs = {
    ...proofs,
    show(quote) {
      setOpen(false)
      proofs.show(quote)
    },
  }
  const jump = (part: Part) => {
    setOpen(false)
    onJump(part)
  }
  return (
    <div className="foot">
      <Glass large className="proofs" onPanEnd={(_, { offset }) => Math.abs(offset.y) > pull && setOpen(offset.y < 0)}>
        <motion.div className="fold" inert={!open} initial={false} animate={{ height: open ? 'auto' : 0 }}>
          <div className="inner">
            <Verdict job={job} parts={parts} onJump={jump} />
            <Checks job={job} proofs={folded} />
          </div>
          <JobActions job={job} />
        </motion.div>
        {proofs.shown === null || open ? (
          <motion.button
            type="button"
            className="summary"
            aria-expanded={open}
            onClick={() => !pulled.current && setOpen(!open)}
            onPointerDown={() => (pulled.current = false)}
            onPanStart={() => (pulled.current = true)}
            onPanEnd={(_, { offset }) => Math.abs(offset.y) > pull && setOpen(offset.y < 0)}
          >
            {!open && <Mark of={job.verdict ?? 'dot'} />}
            <b>{open ? 'Hide the checks' : job.verdict ? verdicts[job.verdict].long : 'Not checked yet'}</b>
            {!open && <span>{job.rows.length} checks</span>}
            <Icon name={open ? 'down' : 'up'} />
          </motion.button>
        ) : (
          <Steps job={job} proofs={proofs} />
        )}
      </Glass>
    </div>
  )
}

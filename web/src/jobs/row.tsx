import { animate, motion, useMotionValue, useTransform } from 'motion/react'
import { memo, useEffect, useRef } from 'react'
import type { Listed } from '../api'
import { Icon } from '../ui/icon'
import { Mark, verdicts } from '../ui/marks'
import { quick, Tick, useNarrow, useTouch } from '../ui/parts'
import { keyOf, whereOf } from './lists'

const gap = 8
const revealed = 160
const longPress = 480
const flick = 400

export interface RowActions {
  onOpen: (job: Listed) => void
  onPick: (job: Listed) => void
  onStatus: (jobs: Listed[], button: Element) => void
  onSkip: (job: Listed) => void
}

interface RowProps extends RowActions {
  job: Listed
  /** Its shelf has jobs with different verdicts, so the row shows its own. */
  mixed: boolean
  picked?: boolean
}

export const Row = memo(function Row({ job, mixed, picked, onOpen, onPick, onStatus, onSkip }: RowProps) {
  const narrow = useNarrow()
  const touch = useTouch()
  const choosing = picked !== undefined
  const swipes = (touch || narrow) && !choosing
  const x = useMotionValue(0)
  const visibility = useTransform(x, value => (value < -1 ? 'visible' : 'hidden'))
  const moved = useRef(false)
  const timer = useRef(0)

  useEffect(() => {
    if (choosing) x.set(0)
  }, [choosing, x])

  const release = () => clearTimeout(timer.current)
  const press = () => {
    moved.current = false
    if (choosing) return
    timer.current = window.setTimeout(() => {
      moved.current = true
      onPick(job)
    }, longPress)
  }
  const tap = () => {
    if (moved.current) return
    if (choosing) onPick(job)
    else if (x.get() < -8) animate(x, 0, quick)
    else onOpen(job)
  }
  const blocked = job.reason && job.verdict !== 'can_apply' ? `${job.reason.check}: ${job.reason.why}` : ''
  const first = job.verdict === 'cant_apply' ? blocked : (job.catch ?? blocked)
  return (
    <motion.li
      className={swipes ? 'row swipes' : 'row'}
      exit={{ opacity: 0, height: 0, marginBottom: -gap }}
      transition={quick}
    >
      {swipes && (
        <motion.div className="swiped" style={{ visibility }} aria-hidden="true">
          <button
            type="button"
            tabIndex={-1}
            onClick={event => {
              animate(x, 0, quick)
              onStatus([job], event.currentTarget)
            }}
          >
            Status
          </button>
          <button type="button" tabIndex={-1} onClick={() => onSkip(job)}>
            Skip
          </button>
        </motion.div>
      )}
      <motion.button
        type="button"
        className="face"
        data-key={keyOf(job)}
        style={{ x }}
        drag={swipes ? 'x' : false}
        dragDirectionLock
        dragConstraints={{ left: -revealed, right: 0 }}
        dragElastic={{ left: 0.12, right: 0 }}
        dragMomentum={false}
        onDragStart={() => {
          moved.current = true
          release()
        }}
        onDragEnd={(_, { velocity }) =>
          animate(x, x.get() < -revealed * 0.4 || velocity.x < -flick ? -revealed : 0, quick)
        }
        onPointerDown={press}
        onPointerUp={release}
        onPointerLeave={release}
        onPointerCancel={release}
        onClick={tap}
        role={choosing ? 'checkbox' : undefined}
        aria-checked={picked}
      >
        {choosing ? <Tick on={picked} /> : mixed && <Mark of={job.verdict ?? 'dot'} />}
        <span className="words">
          <b>{job.title}</b>
          <span>{whereOf(job)}</span>
        </span>
        {first && <span className="why">{first}</span>}
        <span className="age">{job.age?.split(',')[0]}</span>
        <b className="points">
          {job.verdict ? job.score : '–'}
          <i className="hidden"> of 100. {job.verdict ? verdicts[job.verdict].short : 'Not checked'}.</i>
        </b>
      </motion.button>
      {!swipes && !choosing && (
        <button
          type="button"
          className="dots"
          aria-label={`Status of ${job.title}`}
          onClick={event => onStatus([job], event.currentTarget)}
        >
          <Icon name="more" />
        </button>
      )}
    </motion.li>
  )
})

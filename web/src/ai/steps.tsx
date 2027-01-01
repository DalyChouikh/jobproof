import { useState } from 'react'
import type { AIProgram } from '../api'
import { useCopy } from '../ui/copy'
import { OutLink } from '../ui/link'
import { Action } from '../ui/parts'
import { Trouble, Turn } from '../ui/turn'

interface StepsProps {
  program: AIProgram
  looking: boolean
  onLook: () => Promise<AIProgram[] | undefined>
  onBack: () => void
}

/** What the user does to get a program, or to sign in to it. */
export function Steps({ program: { id, name, state, needs, page, steps }, looking, onLook, onBack }: StepsProps) {
  const copy = useCopy()
  const [trouble, setTrouble] = useState('')
  const [copied, setCopied] = useState('')
  const missing = state === 'missing'
  const look = async () => {
    setTrouble('')
    const now = (await onLook())?.find(program => program.id === id)?.state
    if (now === 'missing') setTrouble(`I can’t find ${name} on this computer yet.`)
    else if (now === 'signed_out') setTrouble(missing ? '' : `${name} isn’t signed in yet.`)
    else if (now) onBack()
  }
  return (
    <Turn
      ends={
        <>
          <Action onClick={onBack}>Back</Action>
          <Action primary disabled={looking} onClick={() => void look()}>
            {looking ? 'Looking…' : 'Look again'}
          </Action>
        </>
      }
    >
      <div className="about">
        <h4>{missing ? `Set up ${name}` : `Sign in to ${name}`}</h4>
        {missing && <p>Needs: {needs}</p>}
      </div>
      <ol className="todo">
        {steps.map(({ do: what, line }) => (
          <li key={what}>
            <p>{what}</p>
            {line && (
              <div className="line">
                <code>{line}</code>
                <Action onClick={async () => (await copy(line)) && setCopied(line)}>
                  {copied === line ? 'Copied' : 'Copy'}
                </Action>
              </div>
            )}
          </li>
        ))}
      </ol>
      <p className="soft">
        More help: <OutLink to={page} />
      </p>
      <Trouble text={trouble} />
    </Turn>
  )
}

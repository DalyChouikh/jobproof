import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import type { Event } from './api'
import { App } from './app'
import { call, enter, Gone, listen } from './connection'
import { hearWorks, refresh } from './data'
import { PageProvider } from './page'
import { go, isOpen, routeNow } from './route'
import './style/index.css'
import { Action } from './ui/parts'

function hear({ works, changed }: Event): void {
  hearWorks(works)
  if (changed) refresh()
  else if (works.some(work => work.kind === 'search' && work.state === 'done')) refresh('found')
}

const Message = ({ title, text, children }: { title: string; text: string; children?: ReactNode }) => (
  <main className="scroll">
    <div className="sheetless empty">
      <h1>{title}</h1>
      <p>{text}</p>
      {children}
    </div>
  </main>
)

const root = createRoot(document.getElementById('root')!, {
  onUncaughtError: problem => {
    console.error(problem)
    root.render(
      <Message title="Something broke on this page" text="What you saved is safe.">
        <Action primary onClick={() => location.reload()}>
          Load the page again
        </Action>
      </Message>,
    )
  },
})

try {
  await enter()
  const { look, opens, setupBegun } = await call('start', {})
  if (opens && !isOpen(routeNow())) go({ ...routeNow(), setup: setupBegun ? opens : 'welcome' })
  root.render(
    <StrictMode>
      <PageProvider look={look}>
        <App />
      </PageProvider>
    </StrictMode>,
  )
  await listen(hear)
} catch (problem) {
  root.render(
    problem instanceof Gone ? (
      <Message title="jobproof has stopped" text="To open it again, run jobproof web in your terminal." />
    ) : (
      <Message title="This page can’t open" text={(problem as Error).message} />
    ),
  )
}

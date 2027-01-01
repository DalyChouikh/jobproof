import { AnimatePresence, LayoutGroup, motion, MotionConfig } from 'motion/react'
import { useEffect, useRef } from 'react'
import { useData } from './data'
import { CheckButton, PastedJobs } from './jobs/check'
import { useDecide } from './jobs/decide'
import { Endings } from './jobs/endings'
import { FilterSheet, useFilterCount } from './jobs/filter'
import { jobsIn, keyOf, useList } from './jobs/lists'
import { Mine } from './jobs/mine'
import { foundWhen, Search, useFind } from './jobs/search'
import { useAskStatus } from './jobs/status'
import { useActions, useView } from './page'
import { Paper } from './paper/paper'
import { usualGlass } from './profile/look'
import { Profile, useParts } from './profile/profile'
import { Prepare } from './prepare/prepare'
import { TextPage } from './prepare/text'
import { go, isInside, isOpen, useRoute, type Tab } from './route'
import { Setup } from './setup/setup'
import { useKeys } from './ui/keys'
import { followPointer } from './ui/light'
import { keepFilesOut } from './ui/files'
import { Notes } from './ui/notes'
import { watchPace } from './ui/pace'
import { Action, Bending, calm, Glass, GlassAction, Glide, useNarrow } from './ui/parts'
import { Sheets } from './ui/sheet'
import { Tabs, type Tab as TabOf } from './ui/tabs'

const tabs: TabOf<Tab>[] = [
  { value: 'search', icon: 'find', label: 'Search' },
  { value: 'mine', icon: 'list', label: 'My jobs' },
  { value: 'profile', icon: 'person', label: 'Profile' },
]

function MainTabs({ inline }: { inline?: boolean }) {
  const { tab } = useRoute()
  const { setPicks } = useActions()
  const choose = (tab: Tab) => {
    setPicks(null)
    go({ tab })
  }
  return <Tabs name="Main" tabs={tabs} current={tab} onChoose={choose} inline={inline} />
}

function Title() {
  const { tab } = useRoute()
  const { picks } = useView()
  const { all, jobs } = useList()
  const { value: found } = useData('found', {})
  const narrow = useNarrow()
  const { open: part } = useParts()
  const count = all?.length ?? 0
  const shown = `${jobs.length < count ? `${jobs.length} of ` : ''}${jobsIn(count)}`
  const titles: Record<Tab, string> = {
    search: found ? shown : 'Search',
    mine: 'My jobs',
    profile: (narrow && part?.name) || 'Profile',
  }
  return (
    <div>
      <h1>{picks ? `${picks.length} selected` : titles[tab]}</h1>
      {tab === 'search' && found && <p>{foundWhen(found)}</p>}
    </div>
  )
}

function ListTools({ glass }: { glass?: boolean }) {
  const { tab } = useRoute()
  const { picks } = useView()
  const { setPicks, openSheet } = useActions()
  const { all } = useList()
  const filters = useFilterCount()
  const { running, find } = useFind()
  if (tab === 'profile' || !all?.length) return null
  const Button = glass ? GlassAction : Action
  return (
    <div className="tools">
      <Button onClick={() => setPicks(picks ? null : [])}>{picks ? 'Done' : 'Select'}</Button>
      <Button
        icon="filter"
        layoutId="filter"
        aria-haspopup="dialog"
        onClick={event => openSheet('Sort and filter', <FilterSheet />, event.currentTarget, 'filter')}
      >
        Filter
        {filters > 0 && <span className="count">{filters}</span>}
      </Button>
      {tab === 'search' && !running && (
        <Button icon="find" label="Search again" onClick={find}>
          {glass ? undefined : 'Search again'}
        </Button>
      )}
    </div>
  )
}

const screens: Record<Tab, () => React.ReactNode> = {
  search: Search,
  mine: Mine,
  profile: Profile,
}

function PicksBar() {
  const { picks } = useView()
  const { jobs } = useList()
  const askStatus = useAskStatus()
  const decide = useDecide()
  const chosen = jobs.filter(job => picks?.includes(keyOf(job)))
  return (
    <Glass className="pair glides">
      <Glide />
      <span>{chosen.length} selected</span>
      <Action flat disabled={!chosen.length} onClick={event => askStatus(chosen, event.currentTarget)}>
        Status
      </Action>
      <Action flat disabled={!chosen.length} onClick={() => decide(chosen, 'Skipped')}>
        Skip
      </Action>
    </Glass>
  )
}

const rises = { initial: { y: 112 }, animate: { y: 0 }, exit: { y: 112 } }

function Dock() {
  const narrow = useNarrow()
  const open = isOpen(useRoute())
  const { picks } = useView()
  return (
    <AnimatePresence>
      {narrow && !picks && !open && (
        <motion.div key="tabs" className="dock" {...rises}>
          <MainTabs />
          <CheckButton floats />
        </motion.div>
      )}
      {picks && (
        <motion.div key="picks" className="dock picks" {...rises}>
          <PicksBar />
        </motion.div>
      )}
    </AnimatePresence>
  )
}

function Home() {
  const narrow = useNarrow()
  const route = useRoute()
  const Screen = screens[route.tab]
  return (
    <section className="home" aria-label="Jobs" inert={isOpen(route)}>
      <div className="scroll" key={`${route.tab} ${route.part}`}>
        <div className="fade" />
        {!narrow && (
          <div className="brand">
            job<span>proof</span>
          </div>
        )}
        <div className="sheetless">
          <header className="title">
            <Title />
            {!narrow && <ListTools />}
          </header>
          <Screen />
        </div>
      </div>
      {narrow ? (
        <div className="bar">
          {route.part && <GlassAction icon="back" label="Profile" onClick={() => go({ tab: route.tab })} />}
          <span className="space" />
          <ListTools glass />
        </div>
      ) : (
        <div className="bar top">
          <MainTabs inline />
          <div className="tools">
            <CheckButton />
          </div>
        </div>
      )}
    </section>
  )
}

export function App() {
  const app = useRef<HTMLDivElement>(null)
  const route = useRoute()
  const { look, sheet } = useView()
  const { closeSheet, setPicks, setLook, tell } = useActions()
  const glass = look.glass ?? usualGlass

  useEffect(() => followPointer(app.current!), [])
  useEffect(keepFilesOut, [])
  useEffect(() => {
    const { dataset } = document.documentElement
    dataset.glass = glass
    if (look.theme === 'system') delete dataset.theme
    else dataset.theme = look.theme
  }, [look.theme, glass])
  useEffect(() => {
    if (look.glass || glass !== 'liquid') return
    return watchPace(() => {
      setLook({ ...look, glass: 'frosted' })
      tell({
        text: 'Liquid glass is slow on this computer, so the glass is frosted now. You can change it in Profile.',
      })
    })
  }, [look, glass, setLook, tell])
  useKeys({ Escape: sheet ? closeSheet : !isOpen(route) && (() => setPicks(null)) })
  return (
    <Bending value={glass === 'liquid'}>
      <MotionConfig reducedMotion="user" transition={calm}>
        <LayoutGroup>
          <div ref={app} className="app">
            <div className="behind" inert={!!sheet}>
              <Home />
              <AnimatePresence>
                {route.setup ? (
                  <Setup key="setup" route={route} />
                ) : (
                  isOpen(route) && <Paper key="paper" route={route} />
                )}
              </AnimatePresence>
              <AnimatePresence>
                {isInside(route) &&
                  (route.make ? (
                    <Prepare key={`${route.job} ${route.make} ${route.text}`} route={route} />
                  ) : (
                    <TextPage key={`${route.job} ${route.text}`} route={route} />
                  ))}
              </AnimatePresence>
              <Dock />
            </div>
            <Notes />
            <Endings />
            <PastedJobs />
            <Sheets />
          </div>
        </LayoutGroup>
      </MotionConfig>
    </Bending>
  )
}

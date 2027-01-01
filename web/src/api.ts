// Made by `go test ./internal/web -update` from the types of the program.

export const byValues = ['best', 'newest', 'score'] as const
export type By = (typeof byValues)[number]

export const kindValues = ['search'] as const
export type Kind = (typeof kindValues)[number]

export const levelValues = ['can_apply', 'ask_first', 'cant_apply'] as const
export type Level = (typeof levelValues)[number]

export const linekindValues = ['text', 'item', 'heading'] as const
export type LineKind = (typeof linekindValues)[number]

export const materialValues = ['liquid', 'frosted', 'solid'] as const
export type Material = (typeof materialValues)[number]

export const stateValues = ['running', 'done', 'failed', 'stopped'] as const
export type State = (typeof stateValues)[number]

export const statusValues = ['To apply', 'Applied', 'Screening', 'Interview', 'Technical test', 'Offer', 'Accepted', 'Rejected', 'Withdrawn', 'Skipped', 'Closed'] as const
export type Status = (typeof statusValues)[number]

export const themeValues = ['system', 'light', 'dark'] as const
export type Theme = (typeof themeValues)[number]

export interface Code {
  code: string
}

export interface Dated {
  what: string
  detail?: string
  day: string
}

export interface Decision {
  ids: number[]
  links: string[]
  status: Status
  note?: string
}

export interface Dropped {
  what: string
  why: string
  quote?: string
}

export interface Event {
  works: Work[]
  jobs: boolean
}

export interface Extra {
  about: string
  says: string
  quote: string
}

export interface Found {
  jobs: Listed[]
  alreadyMine: number
  order: By
  sites: Site[]
  oldestAnswer: string
}

export interface Job {
  id?: number
  link: string
  title: string
  company: string
  location: string
  source?: string
  age?: string
  verdict?: Level
  score: number
  reason?: Row
  status?: Status
  checked: boolean
  closed: boolean
  howChecked: string
  aiHelps: boolean
  rows: Row[]
  pay?: Row
  warnings: string[]
  unproven: Dropped[]
  goodToKnow: Extra[]
  questions: string[]
  resumeToSend?: Resume
  scoreParts: Part[]
  scoreNotes: string[]
  ad: Line[]
  days: Dated[]
  links: string[]
  notes?: string
  history: Dated[]
}

export interface JobID {
  id: number
}

export interface Key {
  key: string
}

export interface Line {
  kind: LineKind
  runs: Run[]
}

export interface Link {
  link: string
}

export interface Listed {
  id?: number
  link: string
  title: string
  company: string
  location: string
  source?: string
  age?: string
  verdict?: Level
  score: number
  reason?: Row
  status?: Status
}

export interface Look {
  theme: Theme
  glass?: Material
}

export interface Mine {
  jobs: Listed[]
  order: By
}

export interface None {
}

export interface Order {
  order: By
}

export interface Part {
  name: string
  got: number
  of: number
  unknown?: boolean
  why?: string
}

export interface Problem {
  error: string
}

export interface Program {
  version: string
}

export interface Reader {
  name: string
  always: boolean
}

export interface Resume {
  name: string
  why?: string
  path?: string
}

export interface Row {
  check: string
  level: Level
  why: string
  quote?: string
}

export interface Run {
  text: string
  proves?: string[]
}

export interface Site {
  name: string
  link?: string
  done: boolean
  jobs: number
  whySlow?: string
  whyMissing?: string
}

export interface Start {
  version: string
  setupDone: boolean
  lookingFor: string[]
  ai: Reader | null
  look: Look
}

export interface UndoID {
  undo: number
}

export interface Window {
  window: string
}

export interface Work {
  id: number
  kind: Kind
  state: State
  problem?: string
  sites: Site[]
}

export interface WorkID {
  id: number
}

/** What the page can ask for: what it sends, and what it gets. */
export interface Methods {
  enter: [Code, Key]
  join: [Program, Link]
  bye: [Window, None]
  start: [None, Start]
  stop: [WorkID, None]
  saveLook: [Look, None]
  find: [None, WorkID]
  found: [None, Found | null]
  lead: [Link, Job]
  jobs: [None, Mine]
  job: [JobID, Job]
  saveOrder: [Order, None]
  decide: [Decision, UndoID]
  undo: [UndoID, None]
  visit: [Link, None]
}

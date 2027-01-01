// Made by `go test ./internal/web -update` from the types of the program.

export const actValues = ['add', 'remove', 'end'] as const
export type Act = (typeof actValues)[number]

export const byValues = ['best', 'newest', 'score'] as const
export type By = (typeof byValues)[number]

export const groupValues = ['status', 'country', 'work', 'posted', 'score', 'site', 'wanted'] as const
export type Group = (typeof groupValues)[number]

export const inputValues = ['', 'box', 'pages', 'file', 'folder'] as const
export type Input = (typeof inputValues)[number]

export const kindValues = ['search', 'check', 'read', 'resumes', 'try', 'prepare'] as const
export type Kind = (typeof kindValues)[number]

export const levelValues = ['can_apply', 'ask_first', 'cant_apply'] as const
export type Level = (typeof levelValues)[number]

export const linekindValues = ['text', 'item', 'heading'] as const
export type LineKind = (typeof linekindValues)[number]

export const makingValues = ['resume', 'files', 'letter', 'answer', 'application', 'question', 'follow-up', 'thanks', 'new-date', 'withdraw', 'decline', 'email'] as const
export type Making = (typeof makingValues)[number]

export const materialValues = ['liquid', 'frosted', 'solid'] as const
export type Material = (typeof materialValues)[number]

export const openingValues = ['', 'questions', 'findings', 'again'] as const
export type Opening = (typeof openingValues)[number]

export const readinessValues = ['missing', 'signed_out', 'ready', 'untold'] as const
export type Readiness = (typeof readinessValues)[number]

export const stateValues = ['running', 'done', 'failed', 'stopped'] as const
export type State = (typeof stateValues)[number]

export const statusValues = ['To apply', 'Applied', 'Screening', 'Interview', 'Technical test', 'Offer', 'Accepted', 'Rejected', 'Withdrawn', 'Skipped', 'Closed'] as const
export type Status = (typeof statusValues)[number]

export const themeValues = ['system', 'light', 'dark'] as const
export type Theme = (typeof themeValues)[number]

export interface AIModel {
  id: string
  model: string
}

export interface AIProgram {
  id: string
  name: string
  state: Readiness
  says: string
  caution: string
  model: Model
  askModel: Field | null
  needs: string
  page: string
  steps: Step[]
}

export interface AIs {
  use: string
  always: boolean
  programs: AIProgram[]
}

export interface Again {
  again: boolean
  after: string
}

export interface Answer {
  id: number
  values: string[]
}

export interface Choice {
  choice: string
}

export interface Chosen {
  id: string
  model: string
  always: boolean
}

export interface Code {
  code: string
}

export interface Dated {
  what: string
  detail?: string
  day: string
}

export interface Decided {
  undo: number
  ids: number[]
}

export interface Decision {
  ids: number[]
  links: string[]
  status: Status
  window: string
}

export interface Dropped {
  what: string
  why: string
  quote?: string
}

export interface Event {
  works: Work[]
  changed: boolean
}

export interface Extra {
  about: string
  says: string
  quote: string
}

export interface Facet {
  tag: string
  group: Group
  label: string
  jobs: number
}

export interface Field {
  ask: string
  hint?: string
  options?: Option[]
  many?: boolean
  optional?: boolean
  add?: boolean
  picked?: string[]
  example?: string
  input?: Input
}

export interface Files {
  title: string
  about: string
  names: string[]
  folder: string
  remarks: string[]
  tips: Tip[]
}

export interface Finding {
  fix: boolean
  words?: string
  why: string
  guide?: string
  link?: string
}

export interface Findings {
  lines: FoundLine[]
  choice: Field | null
  later: string
}

export interface Folder {
  path: string
  up?: string
  inside: string[]
}

export interface Found {
  jobs: Listed[]
  alreadyMine: number
  order: By
  facets: Facet[]
  sites: Site[]
  oldestAnswer: string
}

export interface FoundLine {
  id: string
  name: string
  text: string
  missing: boolean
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
  catch?: string
  status?: Status
  tags: string[]
  checked: boolean
  closed: boolean
  readBy?: string
  aiHelps: boolean
  rows: Row[]
  pay?: Row
  warnings: string[]
  unproven: Dropped[]
  goodToKnow: Extra[]
  questions: string[]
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

export interface JobRef {
  id?: number
  link?: string
  window: string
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
  catch?: string
  status?: Status
  tags: string[]
}

export interface Look {
  theme: Theme
  glass?: Material
}

export interface Looking {
  look: boolean
}

export interface Matches {
  options: Option[]
  new: boolean
}

export interface Mine {
  jobs: Listed[]
  order: By
  facets: Facet[]
}

export interface Model {
  id: string
  name: string
  about?: string
  usual: boolean
}

export interface Need {
  make: Making
  text?: number
  name: string
  note: string
  why?: string
  ready: boolean
  now: boolean
}

export interface NewNote {
  ids: number[]
  text: string
}

export interface NewSite {
  work: number
  kind: string
}

export interface NewText {
  job: number
  text: number
  subject?: string
  body: string
}

export interface None {
}

export interface Option {
  value: string
  label: string
  act?: Act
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

export interface Pasted {
  link?: string
  text: string
}

export interface PastedJob {
  link?: string
  text: string
  answers: string[][]
  window: string
}

export interface Path {
  path: string
}

export interface Place {
  name: string
  link?: string
  about: string
  own: boolean
  on: boolean
}

export interface PlaceName {
  name: string
}

export interface PlaceTurn {
  name: string
  on: boolean
}

export interface Problem {
  error: string
}

export interface Profile {
  sections: Section[]
  folder: string
}

export interface Program {
  version: string
}

export interface Proof {
  sentence: string
  from: string[]
}

export interface ReadJob {
  title: string
  company: string
  location: string
}

export interface Reader {
  name: string
  always: boolean
}

export interface Remark {
  fix: boolean
  words?: string
  why: string
  guide?: string
  link?: string
  canConfirm: boolean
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

export interface Said {
  text: string
}

export interface SavedOrFound {
  id?: number
  link?: string
}

export interface Section {
  id: string
  name: string
  rows: Told[]
}

export interface Site {
  name: string
  link?: string
  done: boolean
  jobs: number
  whySlow?: string
  whyMissing?: string
}

export interface SiteVisit {
  link: string
  window: string
  offered: boolean
}

export interface Stage {
  name: string
  at: number
  of: number
}

export interface Start {
  version: string
  setupBegun: boolean
  setupDone: boolean
  opens: Opening
  lookingFor: string[]
  ai: Reader | null
  look: Look
}

export interface Step {
  do: string
  line?: string
}

export interface Talk {
  id: number
  field: Field | null
  first: boolean
  problem?: string
  said?: string
  greeting?: string
  stages?: Stage[]
  asked?: string
  asksAI?: boolean
  found: boolean
  work?: number
  top?: Top
  files?: Files
  text?: number
}

export interface TalkID {
  id: number
}

export interface Text {
  id: number
  kind: Making
  name: string
  question?: string
  subject?: string
  text: string
  by?: string
  state: string
  next?: string
  toFix: number
  found: Remark[]
  file?: string
  mayAsk?: string
  tips: Tip[]
  proofs: Proof[]
}

export interface TextID {
  job: number
  text: number
}

export interface Tip {
  say: string
  guide: string
  link: string
}

export interface Told {
  id: string
  name: string
  ask: string
  answer: string
  brief: string
}

export interface ToldID {
  id: string
}

export interface Top {
  headline: string
  summary: string
  by?: string
  found: Finding[]
}

export interface Trial {
  says: string
  read: ReadJob[]
  caution?: string
}

export interface TrueWords {
  job: number
  text: number
  words: string
}

export interface Typed {
  id: number
  words: string
}

export interface UndoID {
  undo: number
}

export interface Visit {
  link: string
  window: string
}

export interface Wanted {
  job: number
  text: number
  make: Making
  window: string
}

export interface Window {
  window: string
}

export interface Work {
  id: number
  kind: Kind
  state: State
  problem?: string
  window?: string
  link?: string
  job?: number
  title?: string
  sites: Site[]
  make?: Making
  text?: number
  by?: string
  says?: string
  hint?: string
  waits: boolean
  said?: string
  newSite?: string
  trial?: Trial
  next?: Field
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
  decide: [Decision, Decided]
  addNote: [NewNote, Decided]
  undo: [UndoID, None]
  visit: [Link, None]
  check: [Visit, WorkID]
  details: [Pasted, Field[]]
  checkText: [PastedJob, JobID]
  read: [JobRef, WorkID]
  answer: [Answer, Talk]
  back: [TalkID, Talk]
  talk: [TalkID, Talk]
  matching: [Typed, Matches]
  interview: [Again, Talk]
  findings: [None, Findings]
  unread: [None, string[]]
  settle: [Choice, Said]
  readAgain: [None, Talk]
  askToRead: [Window, Talk]
  told: [None, Profile]
  programs: [Looking, AIs]
  chooseAI: [Chosen, None]
  tryAI: [AIModel, Said]
  change: [ToldID, Talk]
  folderAt: [Path, Folder]
  places: [None, Place[]]
  turnPlace: [PlaceTurn, Said]
  dropPlace: [PlaceName, Said]
  keepPlace: [None, Said]
  trySite: [SiteVisit, WorkID]
  addSite: [NewSite, Said]
  neverAsk: [Link, Said]
  needs: [SavedOrFound, Need[]]
  prepare: [Wanted, Talk]
  prepareLead: [Link, JobID]
  text: [TextID, Text]
  saveText: [NewText, Text]
  confirmWords: [TrueWords, Text]
  askToRemove: [TextID, Talk]
}

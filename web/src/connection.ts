import type { Event, Methods, Path, Problem } from './api'

const keyName = 'jobproof-key'
const keyHeader = 'Jobproof-Key'
const firstWait = 500
const longestWait = 8000
const mostTries = 4

export const windowId = crypto.randomUUID()

export class Refused extends Error {}

/** jobproof has stopped, or this page belongs to an earlier start of it. */
export class Gone extends Error {
  constructor() {
    super('jobproof has stopped.')
  }
}

export async function call<M extends keyof Methods>(
  method: M,
  input: Methods[M][0],
  options?: RequestInit,
): Promise<Methods[M][1]> {
  return read(await reach(`/api/${method}`, { method: 'POST', body: JSON.stringify(input), ...options }))
}

export const sendFile = async (file: File): Promise<Path> =>
  read(await reach(`/api/file?name=${encodeURIComponent(file.name)}`, { method: 'POST', body: file }))

async function read<T>(answer: Response): Promise<T> {
  if (answer.status === 401) throw new Gone()
  if (!answer.ok) throw new Refused(((await answer.json()) as Problem).error)
  return answer.json()
}

async function reach(path: string, options?: RequestInit): Promise<Response> {
  try {
    return await fetch(path, { ...options, headers: { [keyHeader]: sessionStorage.getItem(keyName) ?? '' } })
  } catch (problem) {
    if (options?.signal?.aborted) throw problem
    throw new Gone()
  }
}

/** The link that opened this page carries a code that works once. */
export async function enter(): Promise<void> {
  const code = location.hash.slice(1)
  if (code && !code.startsWith('/')) {
    history.replaceState(null, '', location.pathname)
    sessionStorage.setItem(keyName, (await call('enter', { code })).key)
  }
  if (!sessionStorage.getItem(keyName)) throw new Gone()
}

export async function listen(tell: (news: Event) => void): Promise<never> {
  addEventListener('pagehide', () => void call('bye', { window: windowId }, { keepalive: true }).catch(() => {}))
  for (let tries = 0; ; tries++) {
    try {
      const answer = await reach(`/api/events?window=${windowId}`)
      if (answer.status === 401) throw new Gone()
      for await (const line of lines(answer.body!)) {
        tries = 0
        tell(JSON.parse(line))
      }
    } catch (problem) {
      if (problem instanceof Gone && tries >= mostTries) throw problem
    }
    await new Promise(next => setTimeout(next, Math.min(firstWait * 2 ** tries, longestWait)))
  }
}

async function* lines(body: ReadableStream<Uint8Array>): AsyncGenerator<string> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  for (let rest = ''; ;) {
    const { value, done } = await reader.read()
    if (done) return
    const parts = (rest + decoder.decode(value, { stream: true })).split('\n')
    rest = parts.pop()!
    yield* parts
  }
}

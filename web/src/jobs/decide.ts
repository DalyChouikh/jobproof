import { useCallback } from 'react'
import type { Listed, Status } from '../api'
import { call, windowId } from '../connection'
import { useActions } from '../page'

export function useDecide() {
  const { attempt, say, setPicks } = useActions()
  return useCallback(
    async (jobs: Listed[], status: Status) => {
      const ids = jobs.flatMap(job => job.id ?? [])
      const links = jobs.flatMap(job => (job.id ? [] : job.link))
      const done = await attempt(call('decide', { ids, links, status, window: windowId }))
      if (!done) return false
      setPicks(null)
      say({
        text: `${jobs.length === 1 ? jobs[0]!.title : `${jobs.length} jobs`}: ${status}`,
        actions: [{ label: 'Undo', act: () => void attempt(call('undo', { undo: done.undo })) }],
      })
      return true
    },
    [attempt, say, setPicks],
  )
}

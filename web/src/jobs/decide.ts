import { useCallback } from 'react'
import type { Listed, Status } from '../api'
import { call, windowId } from '../connection'
import { useActions } from '../page'
import { aboutJobs } from './lists'
import { useAskNote, useSaved } from './note'

/** Gives jobs a status at once. The user can add a note to it, or take it back. */
export function useDecide() {
  const { attempt, setPicks } = useActions()
  const saved = useSaved()
  const askNote = useAskNote()
  return useCallback(
    async (jobs: Listed[], status: Status) => {
      const about = aboutJobs(jobs)
      const ids = jobs.flatMap(job => job.id ?? [])
      const links = jobs.flatMap(job => (job.id ? [] : job.link))
      const done = await attempt(call('decide', { ids, links, status, window: windowId }))
      if (!done) return false
      saved(`${about}: ${status}`, done, [{ label: 'Add a note', act: () => askNote(done.ids, about) }])
      setPicks(null)
      return true
    },
    [attempt, saved, askNote, setPicks],
  )
}

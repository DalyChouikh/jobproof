import { useFilter, useList } from './lists'
import { Empty, NoneFits } from './search'
import { Shelves, Waiting } from './shelves'

export function Mine() {
  const { all, jobs, problem } = useList()
  const { reset } = useFilter()
  if (!all) return problem ? <Empty title="That didn’t work" text={problem.message} /> : <Waiting />
  if (!all.length) return <Empty title="No saved jobs yet" />
  return (
    <>
      <Shelves />
      {!jobs.length && <NoneFits onShowAll={reset} />}
    </>
  )
}

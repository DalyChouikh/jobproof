import { useEffect } from 'react'

const program = 'jobproof'
const titles: string[] = []

const show = () => void (document.title = [titles.at(-1), program].filter(Boolean).join(' – '))

/** What lies on top names the window. */
export function useTitle(title: string | undefined): void {
  useEffect(() => {
    if (!title) return
    titles.push(title)
    show()
    return () => {
      titles.splice(titles.lastIndexOf(title), 1)
      show()
    }
  }, [title])
}

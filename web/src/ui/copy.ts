import { useActions } from '../page'

const refused = 'The browser doesn’t let me copy. Select the text, and copy it yourself.'

export function useCopy() {
  const { say } = useActions()
  return (text: string, done: string) =>
    navigator.clipboard.writeText(text).then(
      () => say({ text: done }),
      () => say({ text: refused }),
    )
}

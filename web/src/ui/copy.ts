import { useActions } from '../page'

const refused = 'The browser doesn’t let me copy. Select the text, and copy it yourself.'

export function useCopy() {
  const { say } = useActions()
  return (text: string, done?: string): Promise<boolean> =>
    navigator.clipboard.writeText(text).then(
      () => {
        if (done) say({ text: done })
        return true
      },
      () => {
        say({ text: refused })
        return false
      },
    )
}

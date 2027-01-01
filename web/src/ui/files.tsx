import { useEffect, useRef, useState, type DragEvent } from 'react'
import type { Folder } from '../api'
import { call, sendFile } from '../connection'
import { Icon } from './icon'
import { Choices, pathEnd, pickedFirst, type EditorProps } from './options'
import { Action, Glide } from './parts'
import { Trouble, useTrouble } from './turn'

const readable = '.pdf,.docx,.odt,.txt,.md'

/** A file that is dropped beside its place would open instead of the page. */
export function keepFilesOut(): () => void {
  const lifetime = new AbortController()
  for (const type of ['dragover', 'drop']) {
    addEventListener(type, event => event.preventDefault(), { signal: lifetime.signal })
  }
  return () => lifetime.abort()
}

/** The page never learns where a file is, so jobproof gets a copy of it. */
export function FilePicker({ field, values, onChange }: EditorProps) {
  const [options, setOptions] = useState(() => pickedFirst(field, pathEnd))
  const [over, setOver] = useState(false)
  const [sending, setSending] = useState(false)
  const { trouble, attempt } = useTrouble()
  const chooser = useRef<HTMLInputElement>(null)

  const take = async (files: File[]) => {
    const wanted = field.many ? files : files.slice(0, 1)
    const paths: string[] = []
    setSending(true)
    await attempt(async () => {
      for (const file of wanted) paths.push((await sendFile(file)).path)
    })
    setSending(false)
    if (!paths.length) return
    const fresh = paths.filter(path => !options.some(({ value }) => value === path))
    setOptions([...fresh.map(value => ({ value, label: pathEnd(value) })), ...options])
    onChange(field.many ? [...new Set([...values, ...paths])] : paths)
  }
  const drop = (event: DragEvent) => {
    setOver(false)
    void take([...event.dataTransfer.files])
  }
  const leave = ({ currentTarget, relatedTarget }: DragEvent) => {
    if (!currentTarget.contains(relatedTarget as Node | null)) setOver(false)
  }
  return (
    <>
      {options.length > 0 && <Choices options={options} many values={values} onChange={onChange} />}
      <div
        className="drop"
        data-over={over || undefined}
        onDragOver={() => setOver(true)}
        onDragLeave={leave}
        onDrop={drop}
      >
        <input
          ref={chooser}
          type="file"
          hidden
          multiple={field.many}
          accept={readable}
          onChange={({ target }) => {
            void take([...target.files!])
            target.value = ''
          }}
        />
        <Action icon="plus" disabled={sending} onClick={() => chooser.current!.click()}>
          {options.length ? 'Another file' : 'Choose a file'}
        </Action>
        <p className="soft">
          {sending ? 'Reading it…' : 'Or drop it here. I keep a copy in the jobproof folder, and read that one.'}
        </p>
      </div>
      <Trouble text={trouble} />
    </>
  )
}

export function FolderPicker({ id, field, values, onChange }: EditorProps) {
  const path = values[0] ?? ''
  const [folder, setFolder] = useState<Folder>()
  useEffect(() => {
    let here = true
    call('folderAt', { path }).then(
      found => here && setFolder(found),
      () => {},
    )
    return () => void (here = false)
  }, [path])
  const inside = folder?.inside ?? []
  return (
    <>
      <input
        id={id}
        value={path}
        placeholder={field.example}
        onChange={event => onChange([event.target.value])}
        autoComplete="off"
      />
      {folder && (
        <>
          <p className="soft path">{folder.path}</p>
          <ul className="options glides long" key={folder.path}>
            <Glide />
            {folder.up && (
              <li>
                <button type="button" onClick={() => onChange([folder.up!])}>
                  <Icon name="up" size={24} />
                  <span>The folder above</span>
                </button>
              </li>
            )}
            {inside.map(one => (
              <li key={one}>
                <button type="button" onClick={() => onChange([one])}>
                  <Icon name="folder" size={24} />
                  <span>{pathEnd(one)}</span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  )
}

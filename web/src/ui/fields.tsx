import { useId, useState, type ReactNode } from 'react'
import type { Act, Field } from '../api'
import { FilePicker, FolderPicker } from './files'
import { Answers, Choices, type EditorProps, type Find } from './options'
import { Action } from './parts'
import { Picker } from './picker'
import { Trouble, Turn } from './turn'

const shortList = 12

const isTyped = ({ options, many }: Field) => !options?.length && !many
const isLong = ({ input }: Field) => input === 'box' || input === 'pages'
const isEnough = (field: Field) => !field.many && (!isTyped(field) || field.input === 'file')
const isSearched = ({ add, options = [], input }: Field) => !input && (add || options.length > shortList)

function TextField({ id, field, values, onChange }: EditorProps) {
  const Input = isLong(field) ? 'textarea' : 'input'
  return (
    <Input
      id={id}
      value={values[0] ?? ''}
      placeholder={field.example}
      onChange={(event: { target: { value: string } }) => onChange([event.target.value])}
    />
  )
}

interface FieldProps extends Omit<EditorProps, 'id'> {
  /** The answer is given as soon as something is chosen. */
  atOnce?: boolean
  /** How many options a page has. Without it, a long list scrolls. */
  perPage?: number
}

function Editor({ atOnce, perPage, ...props }: FieldProps & { id: string }) {
  const { field, find, values, onChange } = props
  const options = field.options ?? []
  if (field.input === 'file') return <FilePicker {...props} />
  if (field.input === 'folder') return <FolderPicker {...props} />
  if (isTyped(field)) return <TextField {...props} />
  if (find && (isSearched(field) || (perPage && options.length > perPage)))
    return <Picker {...props} find={find} perPage={perPage} />
  const List = atOnce ? Answers : Choices
  return <List options={options} many={field.many} values={values} onChange={onChange} />
}

export function FieldEditor(props: FieldProps) {
  const { ask, hint } = props.field
  const id = useId()
  return (
    <div className="field" role="group" aria-labelledby={`${id}-ask`}>
      <div className="about">
        <label id={`${id}-ask`} htmlFor={id}>
          {ask}
        </label>
        {hint && <p>{hint}</p>}
      </div>
      <Editor {...props} id={id} />
    </div>
  )
}

interface FormProps {
  fields: Field[]
  /** Stands above the questions. */
  children?: ReactNode
  done: string
  trouble?: string
  find?: Find
  onType?: (answers: string[][]) => void
  onDone: (answers: string[][]) => void
  onBack?: () => void
}

/** Several questions at once. */
export function Form({ fields, children, done, trouble, find, onType, onDone, onBack }: FormProps) {
  const [answers, setAnswers] = useState(() => fields.map(({ picked }) => picked ?? []))
  const change = (next: string[][]) => {
    setAnswers(next)
    onType?.(next)
  }
  const skips = fields.every((field, index) => field.optional && isTyped(field) && !answers[index]!.join('').trim())
  const [only] = fields
  const chosen = fields.length === 1 && only!.many && isSearched(only!) ? answers[0]!.length : 0
  const ends = (
    <>
      {chosen > 0 && (
        <span className="tally" role="status">
          {chosen} chosen
        </span>
      )}
      {onBack && <Action onClick={onBack}>Back</Action>}
      <Action primary type="submit">
        {skips ? 'Skip' : done}
      </Action>
    </>
  )
  return (
    <Turn onSend={() => onDone(answers)} ends={ends}>
      {children}
      {fields.map((field, index) => (
        <FieldEditor
          key={field.ask}
          field={field}
          find={find}
          values={answers[index]!}
          onChange={values => change(answers.with(index, values))}
        />
      ))}
      <Trouble text={trouble} />
    </Turn>
  )
}

interface QuestionProps extends Pick<FormProps, 'children'>, Pick<FieldProps, 'perPage'> {
  field: Field
  /** An answer from before can stay as it is. */
  keeps?: boolean
  trouble?: string
  find?: Find
  onType?: (values: string[]) => void
  onAnswer: (values: string[]) => void
  onBack?: () => void
}

/** One question. When the answer is one of a few, choosing it is enough. */
export function Question(props: QuestionProps) {
  const { field, keeps, children, trouble, find, perPage, onType, onAnswer, onBack } = props
  if (!isEnough(field)) {
    return (
      <Form
        fields={[field]}
        done="Continue"
        trouble={trouble}
        find={find}
        onType={([values]) => onType?.(values!)}
        onDone={([values]) => onAnswer(values!)}
        onBack={onBack}
      >
        {children}
      </Form>
    )
  }
  const thatDoes = (wanted: Act) => field.options?.find(({ act }) => act === wanted)
  const [end, remove] = [thatDoes('end'), thatDoes('remove')]
  const kept = end ? [end.value] : keeps && field.picked?.some(Boolean) ? field.picked : undefined
  return (
    <Turn
      ends={
        (onBack || kept) && (
          <>
            {remove && (
              <Action flat className="apart" icon="bin" onClick={() => onAnswer([remove.value])}>
                {remove.label}
              </Action>
            )}
            {onBack && <Action onClick={onBack}>Back</Action>}
            {kept && (
              <Action primary onClick={() => onAnswer(kept)}>
                {end && !keeps ? end.label : 'Continue'}
              </Action>
            )}
          </>
        )
      }
    >
      {children}
      <FieldEditor
        atOnce
        field={{ ...field, options: field.options?.filter(option => option !== end && option !== remove) }}
        find={find}
        perPage={perPage}
        values={field.picked ?? []}
        onChange={onAnswer}
      />
      <Trouble text={trouble} />
    </Turn>
  )
}

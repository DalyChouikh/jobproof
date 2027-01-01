import { useId, useState } from 'react'
import type { Field } from '../api'
import { FilePicker, FolderPicker } from './files'
import { Answers, Choices, type EditorProps, type Find } from './options'
import { Action } from './parts'
import { Picker } from './picker'
import { Trouble, Turn } from './turn'

const shortList = 12

const isTyped = ({ options, many }: Field) => !options?.length && !many
const isLong = ({ input }: Field) => input === 'box' || input === 'pages'
const isEnough = (field: Field) => !field.many && (!isTyped(field) || field.input === 'file')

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
}

function Editor({ atOnce, ...props }: FieldProps & { id: string }) {
  const { field, find, values, onChange } = props
  const options = field.options ?? []
  if (field.input === 'file') return <FilePicker {...props} />
  if (field.input === 'folder') return <FolderPicker {...props} />
  if (isTyped(field)) return <TextField {...props} />
  if (find && (field.add || options.length > shortList)) return <Picker {...props} find={find} />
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
  done: string
  trouble?: string
  find?: Find
  onType?: (answers: string[][]) => void
  onDone: (answers: string[][]) => void
  onBack?: () => void
}

/** Several questions at once. */
export function Form({ fields, done, trouble, find, onType, onDone, onBack }: FormProps) {
  const [answers, setAnswers] = useState(() => fields.map(({ picked }) => picked ?? []))
  const change = (next: string[][]) => {
    setAnswers(next)
    onType?.(next)
  }
  const skips = fields.every((field, index) => field.optional && isTyped(field) && !answers[index]!.join('').trim())
  return (
    <Turn onSend={() => onDone(answers)}>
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
      <div className="ends">
        {onBack && <Action onClick={onBack}>Back</Action>}
        <Action primary type="submit">
          {skips ? 'Skip' : done}
        </Action>
      </div>
    </Turn>
  )
}

interface QuestionProps {
  field: Field
  trouble?: string
  find?: Find
  onType?: (values: string[]) => void
  onAnswer: (values: string[]) => void
  onBack?: () => void
}

/** One question. When the answer is one of a few, choosing it is enough. */
export function Question({ field, trouble, find, onType, onAnswer, onBack }: QuestionProps) {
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
      />
    )
  }
  return (
    <>
      <FieldEditor atOnce field={field} find={find} values={field.picked ?? []} onChange={onAnswer} />
      <Trouble text={trouble} />
      {onBack && (
        <div className="ends">
          <Action onClick={onBack}>Back</Action>
        </div>
      )}
    </>
  )
}

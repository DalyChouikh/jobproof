import type { ReactNode } from 'react'

export interface Part {
  id: string
  title: string
  body: ReactNode
}

export const More = ({ parts }: { parts: Part[] }) => (
  <div className="more">
    {parts.map(({ id, title, body }) => (
      <section key={id} data-part={id}>
        <h3>{title}</h3>
        {body}
      </section>
    ))}
  </div>
)

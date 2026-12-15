interface Props {
  title: string
  description: string
}

export function Placeholder({ title, description }: Props) {
  return (
    <section>
      <h1>{title}</h1>
      <p className="lead">{description}</p>
      <p className="notice">Dieser Bereich wird in Phase 4 (Weboberfläche) umgesetzt.</p>
    </section>
  )
}

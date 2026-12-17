import { TRACE_STEPS, workspace } from "../../../lib/fixture"
import { readSession } from "../../../lib/session"

export default async function TracePage() {
  const session = await readSession()
  const row = session ? workspace(session.workspaceId) : undefined
  if (!row) return null
  return (
    <section>
      <h1>Live Dollar Trace</h1>
      <ol>
        {TRACE_STEPS.map((step) => (
          <li key={step} data-step={step}>{step}</li>
        ))}
      </ol>
      <p data-testid="trace-id">{row.traceId}</p>
    </section>
  )
}

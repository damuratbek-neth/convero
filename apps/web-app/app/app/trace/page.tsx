import { TRACE_STEPS, workspace } from "../../../lib/fixture"
import { platformJSON } from "../../../lib/platform"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function TracePage() {
  const session = await readSession()
  if (!session) return null
  if (!useFixture()) {
    const live = await platformJSON<{ steps: string[]; trace_id: string }>(
      `/analytics/trace?workspace_id=${session.workspaceId}&region_id=${session.regionId}`,
    )
    const steps = live?.steps?.length ? live.steps : []
    return (
      <section>
        <h1>Live Dollar Trace</h1>
        <ol>
          {steps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
        <p data-testid="trace-id">{live?.trace_id ?? ""}</p>
      </section>
    )
  }
  const row = workspace(session.workspaceId)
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

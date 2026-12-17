import { DomainForm } from "../../../components/domain"
import { appDomain } from "../../../lib/env"
import { readHealthSafe } from "../../../lib/session"

export default async function AgencyPage() {
  const safe = await readHealthSafe()
  return (
    <section>
      <h1>Agency Command Center</h1>
      <p data-testid="health-safe">{safe ? "Health-safe telemetry is on" : "Health-safe telemetry is off"}</p>
      <form action="/api/health-safe" method="post">
        <button type="submit">Toggle health-safe telemetry</button>
      </form>
      <DomainForm appDomain={appDomain()} />
    </section>
  )
}

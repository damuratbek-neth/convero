import { DomainForm } from "../../../components/domain"
import { appDomain } from "../../../lib/env"
import { readHealthSafe } from "../../../lib/session"

export default async function AgencyPage() {
  const safe = await readHealthSafe()
  return (
    <section>
      <h1>Agency</h1>
      <p>Invite a teammate as owner, admin, or member. Attaching a client workspace is a separate grant. A signed Paddle webhook is what changes the subscription. This screen does not.</p>
      <p data-testid="health-safe">{safe ? "Health-safe telemetry is on" : "Health-safe telemetry is off"}</p>
      <form action="/api/health-safe" method="post">
        <button type="submit">Toggle health-safe telemetry</button>
      </form>
      <DomainForm appDomain={appDomain()} />
    </section>
  )
}

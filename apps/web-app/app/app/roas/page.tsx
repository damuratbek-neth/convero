import { workspace } from "../../../lib/fixture"
import { platformJSON } from "../../../lib/platform"
import { useFixture } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function RoasPage() {
  const session = await readSession()
  if (!session) return null
  if (!useFixture()) {
    const live = await platformJSON<{ name: string; spend_cents: number; revenue_cents: number }>(
      `/analytics/roas?workspace_id=${session.workspaceId}&region_id=${session.regionId}`,
    )
    if (!live || live.spend_cents === 0) return <p>ClickHouse has no creative row for this workspace.</p>
    const roas = (live.revenue_cents / live.spend_cents).toFixed(2)
    return (
      <section>
        <h1>Creative ROAS</h1>
        <table>
          <tbody>
            <tr>
              <td data-testid="creative">{live.name}</td>
              <td data-testid="roas">{roas}</td>
            </tr>
          </tbody>
        </table>
      </section>
    )
  }
  const row = workspace(session.workspaceId)
  if (!row) return null
  const roas = (row.creativeRevenueCents / row.creativeSpendCents).toFixed(2)
  return (
    <section>
      <h1>Creative ROAS</h1>
      <table>
        <thead>
          <tr>
            <th>Ad creative</th>
            <th>Spend</th>
            <th>Revenue</th>
            <th>ROAS</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td data-testid="creative">{row.creative}</td>
            <td>${(row.creativeSpendCents / 100).toFixed(2)}</td>
            <td>${(row.creativeRevenueCents / 100).toFixed(2)}</td>
            <td data-testid="roas">{roas}</td>
          </tr>
        </tbody>
      </table>
    </section>
  )
}

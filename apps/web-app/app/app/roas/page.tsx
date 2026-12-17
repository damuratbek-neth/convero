import { workspace } from "../../../lib/fixture"
import { assertFixtureAllowed } from "../../../lib/production"
import { readSession } from "../../../lib/session"

export default async function RoasPage() {
  assertFixtureAllowed("Creative ROAS")
  const session = await readSession()
  const row = session ? workspace(session.workspaceId) : undefined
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

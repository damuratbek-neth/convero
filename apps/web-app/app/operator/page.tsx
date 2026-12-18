import { env, appDomain } from "../../lib/env"

type Search = { workspace_id?: string }

export default async function OperatorPage({ searchParams }: { searchParams: Promise<Search> }) {
  const params = await searchParams
  const id = params.workspace_id ?? ""
  const domain = appDomain()
  const result = id ? await lookup(id) : ""
  return (
    <main>
      <h1>Operator</h1>
      <p>Cell health, billing state, abuse signals, and a search by workspace id. Message bodies, receipt photos, phone, email, and vault plaintext stay closed.</p>
      <p>Domain {domain}</p>
      <form action="/operator" method="get">
        <label htmlFor="workspace_id">Workspace id</label>
        <input id="workspace_id" name="workspace_id" defaultValue={id} />
        <button type="submit">Search</button>
      </form>
      {result ? <p>{result}</p> : null}
      <p>Emergency access needs a break-glass record: who, which workspace, why, and until when. That record is written to the audit log.</p>
    </main>
  )
}

async function lookup(id: string): Promise<string> {
  const actor = env("OPERATOR_ACTOR")
  const platform = env("PLATFORM_URL")
  if (!actor || !platform) return "Operator identity is not configured."
  const response = await fetch(`${platform.replace(/\/$/, "")}/operator/workspaces?workspace_id=${encodeURIComponent(id)}`, {
    headers: { "x-operator": actor },
    cache: "no-store",
  })
  if (!response.ok) return "Search is closed."
  const body = (await response.json()) as {
    name?: string
    region_id?: string
    tier_cents?: number
    number_status?: string
    deletion_status?: string
  }
  return [body.name, body.region_id, body.tier_cents, body.number_status, body.deletion_status].filter((item) => item !== undefined && item !== "").join(" ")
}

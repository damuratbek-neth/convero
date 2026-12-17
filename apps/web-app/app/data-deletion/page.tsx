import { appDomain, env } from "../../lib/env"

export const dynamic = "force-dynamic"

export default function DataDeletionPage() {
  const domain = appDomain()
  return (
    <main>
      <h1>Data deletion</h1>
      <ol>
        <li>Sign in and select the workspace.</li>
        <li>
          {env("PUBLIC_PRIVACY_EMAIL")
            ? `Send the workspace id to ${env("PUBLIC_PRIVACY_EMAIL")}.`
            : `Send the workspace id to the privacy contact published for ${domain}.`}
        </li>
        <li>We delete that workspace&apos;s vault rows, conversations, and revenue events.</li>
      </ol>
      <p>
        Meta&apos;s signed callback is <code>POST https://ingest.{domain}/webhooks/meta/data-deletion</code>.
      </p>
    </main>
  )
}

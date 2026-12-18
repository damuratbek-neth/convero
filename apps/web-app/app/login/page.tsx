import { env } from "../../lib/env"
import { isProductionLock } from "../../lib/production"

export const dynamic = "force-dynamic"

export default function LoginPage() {
  const mock = env("AUTH_PROVIDER") === "mock" && !isProductionLock()
  return (
    <main>
      <h1>Sign in</h1>
      <p>Sessions use OIDC and OAuth 2.0. Passkeys are ready on the session record.</p>
      {mock ? (
        <form action="/api/auth/mock" method="post">
          <button type="submit">Continue</button>
          <button type="submit" name="passkey" value="1">Use a passkey</button>
        </form>
      ) : (
        <>
          <form action="/api/auth/oidc" method="post">
            <button type="submit">Continue with OIDC</button>
          </form>
          <p>An invitation is required. This form does not set a session.</p>
        </>
      )}
    </main>
  )
}

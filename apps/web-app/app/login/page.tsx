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
        <p>The mock provider is off. Set OIDC_ISSUER before a live sign-in.</p>
      )}
    </main>
  )
}

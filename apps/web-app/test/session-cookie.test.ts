import assert from "node:assert/strict"
import test from "node:test"
import { requestIsSecure } from "../lib/request-secure.ts"

test("session cookie Secure follows https and X-Forwarded-Proto", () => {
  const local = new Request("http://localhost:3000/api/auth/mock")
  assert.equal(requestIsSecure(local), false)

  const direct = new Request("https://convero.example/api/auth/mock")
  assert.equal(requestIsSecure(direct), true)

  const proxied = new Request("http://web-app:3000/api/auth/mock", {
    headers: { "x-forwarded-proto": "https" },
  })
  assert.equal(requestIsSecure(proxied), true)

  const chain = new Request("http://web-app:3000/api/workspace", {
    headers: { "x-forwarded-proto": "https, http" },
  })
  assert.equal(requestIsSecure(chain), true)

  const httpProxy = new Request("http://web-app:3000/api/auth/mock", {
    headers: { "x-forwarded-proto": "http" },
  })
  assert.equal(requestIsSecure(httpProxy), false)
})

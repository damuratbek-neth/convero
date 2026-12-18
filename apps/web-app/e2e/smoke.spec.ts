import { expect, type Page, test } from "@playwright/test"

const traceSteps = [
  "Ad Creative",
  "Edge Click",
  "Chat/Receipt",
  "Confidence and AOV Gate",
  "CAPI HTTP 200",
  "EMQ",
  "OpenTelemetry trace id",
]

async function signIn(page: Page) {
  await page.goto("/login")
  await page.getByRole("button", { name: "Continue" }).click()
  await expect(page.getByTestId("passkey")).toHaveText("Passkey ready")
}

test("pricing annual toggle", async ({ page }) => {
  await page.goto("/pricing")
  await expect(page.getByTestId("price-Starter")).toHaveText("$49.00")
  await expect(page.getByTestId("price-Pro")).toHaveText("$129.00")
  await expect(page.getByTestId("price-Scale")).toHaveText("$249.00")
  await expect(page.getByTestId("price-Agency Core")).toHaveText("$349.00")
  await expect(page.getByTestId("price-Agency Scale")).toHaveText("$699.00")
  await page.getByTestId("annual-toggle").click()
  await expect(page.getByTestId("price-Starter")).toHaveText("$39.20")
  await expect(page.getByTestId("price-Pro")).toHaveText("$103.20")
  await expect(page.getByTestId("price-Scale")).toHaveText("$199.20")
  await expect(page.getByTestId("price-Agency Core")).toHaveText("$279.20")
  await expect(page.getByTestId("price-Agency Scale")).toHaveText("$559.20")
})

test("public legal pages", async ({ page }) => {
  await page.goto("/")
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS",
  )
  await page.goto("/privacy")
  await expect(page.getByText("GDPR and CCPA")).toBeVisible()
  await expect(page.getByText("Meta API disclosures")).toBeVisible()
  await page.goto("/terms")
  await expect(page.getByText("Paddle is the Merchant of Record")).toBeVisible()
  await page.goto("/refund-policy")
  await expect(page.getByText("14-day refund")).toBeVisible()
  await page.goto("/data-deletion")
  await expect(page.getByText("POST https://ingest.convero.example/webhooks/meta/data-deletion")).toBeVisible()
  await expect(page.locator("main")).not.toContainText("@")
})

test("X-Ray leaves ctwa_clid empty", async ({ page }) => {
  await signIn(page)
  await expect(page.getByTestId("ctwa")).toHaveText("ctwa_clid: not observed")
  await expect(page.getByText("a missing ctwa_clid is left empty")).toBeVisible()
})

test("Live Dollar Trace timeline", async ({ page }) => {
  await signIn(page)
  await page.goto("/app/trace")
  for (const step of traceSteps) {
    await expect(page.getByRole("listitem").filter({ hasText: step })).toBeVisible()
  }
  await expect(page.getByTestId("trace-id")).toHaveText("otel-north-1")
})

test("PWA approve and reject", async ({ page }) => {
  await signIn(page)
  await page.goto("/app/queue")
  await page.getByTestId("approve-0.72").click()
  await expect(page.getByTestId("hitl-result")).toHaveText("HumanApprovalWorkflow human_approval approve")
  await page.getByTestId("reject-0.88").click()
  await expect(page.getByTestId("hitl-result")).toHaveText("HumanApprovalWorkflow human_approval reject")
})

test("workspace switcher isolates the other workspace", async ({ page }) => {
  await signIn(page)
  await expect(page.getByTestId("spend")).toHaveText("$1200.00 spend")
  await page.goto("/app/roas")
  await expect(page.getByTestId("creative")).toHaveText("Spring")
  const denied = await page.request.post("/api/workspace", {
    form: { workspaceId: "99999999-9999-9999-9999-999999999999" },
  })
  expect(denied.status()).toBe(403)
  await page.goto("/app/agency")
  await page.locator("#workspaceId").selectOption({ label: "South" })
  await page.getByRole("button", { name: "Switch workspace" }).click()
  await expect(page.getByTestId("active-workspace")).toHaveText("South")
  await page.goto("/app/xray")
  await expect(page.getByTestId("spend")).toHaveText("$800.00 spend")
  await page.goto("/app/roas")
  await expect(page.getByTestId("creative")).toHaveText("Harbor")
  await expect(page.getByTestId("creative")).not.toHaveText("Spring")
})

test("mocked Paddle checkout does not write the quota", async ({ page }) => {
  await signIn(page)
  await page.goto("/app/checkout")
  await page.getByRole("button", { name: "Card" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("A signed Paddle webhook is what writes the subscription.")
  await page.getByRole("button", { name: "Apple Pay Express" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Apple Pay Express")
  await page.getByRole("button", { name: "Google Pay Express" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Google Pay Express")
  await page.getByRole("button", { name: "Pix Automático" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Pix Automático")
  await page.getByRole("button", { name: "Mada" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Mada")
})

import { expect, test } from "@playwright/test"

test("public pages, pricing toggle, and legal copy", async ({ page }) => {
  await page.goto("/")
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS",
  )
  await expect(page.getByText("0% Meta fee markup.")).toBeVisible()
  await expect(page.getByText("WhatsApp Coexistence.")).toBeVisible()
  await expect(page.getByText("Google and TikTok are Wave-2 ready.")).toBeVisible()

  await page.goto("/pricing")
  await expect(page.getByTestId("price-Starter")).toHaveText("$49.00")
  await expect(page.getByTestId("price-Agency Scale")).toHaveText("$699.00")
  await page.getByTestId("annual-toggle").click()
  await expect(page.getByTestId("price-Starter")).toHaveText("$39.20")
  await expect(page.getByTestId("price-Pro")).toHaveText("$103.20")
  await expect(page.getByTestId("price-Scale")).toHaveText("$199.20")
  await expect(page.getByTestId("price-Agency Core")).toHaveText("$279.20")
  await expect(page.getByTestId("price-Agency Scale")).toHaveText("$559.20")

  await page.goto("/privacy")
  await expect(page.getByText("GDPR and CCPA")).toBeVisible()
  await expect(page.getByText("Meta API disclosures")).toBeVisible()
  await page.goto("/terms")
  await expect(page.getByText("Paddle is the Merchant of Record")).toBeVisible()
  await page.goto("/refund-policy")
  await expect(page.getByText("14-day refund")).toBeVisible()
  await page.goto("/data-deletion")
  await expect(page.getByText("POST https://ingest.convero.example/webhooks/meta/data-deletion")).toBeVisible()

  const manifest = await page.request.get("/manifest.webmanifest")
  expect(manifest.ok()).toBeTruthy()
  expect(await manifest.json()).toMatchObject({ theme_color: "#115496", start_url: "/app/queue" })
  const worker = await page.request.get("/sw.js")
  expect(await worker.text()).toContain("skipWaiting")
})

test("product screens, queue, agency switch, and mocked checkout", async ({ page }) => {
  await page.goto("/login")
  await expect(page.getByRole("button", { name: "Use a passkey" })).toBeVisible()
  await page.getByRole("button", { name: "Continue" }).click()
  await expect(page.getByTestId("passkey")).toHaveText("Passkey ready")
  await expect(page.getByTestId("spend")).toHaveText("$1200.00 spend")
  await expect(page.getByTestId("chats")).toHaveText("40 chats")
  await expect(page.getByTestId("ctwa")).toHaveText("ctwa_clid: not observed")

  await page.goto("/app/onboarding")
  await page.getByRole("button", { name: "Start Embedded Signup v4" }).click()
  await expect(page.getByTestId("signup-note")).toContainText("Historical ctwa_clid is not backfilled")

  await page.goto("/app/roas")
  await expect(page.getByTestId("creative")).toHaveText("Spring")
  await expect(page.getByTestId("roas")).toHaveText("4.00")

  await page.goto("/app/trace")
  for (const step of ["Ad Creative", "Edge Click", "Chat/Receipt", "Confidence and AOV Gate", "CAPI HTTP 200", "EMQ", "OpenTelemetry trace id"]) {
    await expect(page.getByRole("listitem").filter({ hasText: step })).toBeVisible()
  }
  await expect(page.getByTestId("trace-id")).toHaveText("otel-north-1")

  await page.goto("/app/queue")
  await page.getByTestId("approve-0.72").click()
  await expect(page.getByTestId("hitl-result")).toHaveText("HumanApprovalWorkflow human_approval approve")
  await page.getByTestId("reject-0.88").click()
  await expect(page.getByTestId("hitl-result")).toHaveText("HumanApprovalWorkflow human_approval reject")

  await page.goto("/app/agency")
  await expect(page.getByTestId("health-safe")).toHaveText("Health-safe telemetry is on")
  await page.getByRole("button", { name: "Toggle health-safe telemetry" }).click()
  await expect(page.getByTestId("health-safe")).toHaveText("Health-safe telemetry is off")
  await expect(page.getByTestId("cname-state")).toHaveText("active")
  await expect(page.getByTestId("cname-target")).toHaveText("t.convero.example")
  await page.locator("#hostname").fill("shop.moved.example")
  await expect(page.getByTestId("cname-state")).toHaveText("moved")
  await page.locator("#workspaceId").selectOption({ label: "South" })
  await page.getByRole("button", { name: "Switch workspace" }).click()
  await expect(page.getByTestId("active-workspace")).toHaveText("South")

  await page.goto("/app/xray")
  await expect(page.getByTestId("spend")).toHaveText("$800.00 spend")
  await expect(page.getByTestId("chats")).toHaveText("12 chats")
  await page.goto("/app/roas")
  await expect(page.getByTestId("creative")).toHaveText("Harbor")

  await page.goto("/app/checkout")
  await page.getByRole("button", { name: "Card" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("1 workspace and 2000 attributed conversations")
  await page.getByRole("button", { name: "Apple Pay Express" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Apple Pay Express")
  await page.getByRole("button", { name: "Google Pay Express" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Google Pay Express")
  await page.getByRole("button", { name: "Pix Automático" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Pix Automático")
  await page.getByRole("button", { name: "Mada" }).click()
  await expect(page.getByTestId("checkout-result")).toContainText("Mada")
})

import { env } from "./env"
import { CHECKOUT_METHODS, planByPrice, type CheckoutMethod } from "./plans"
import { isProductionLock } from "./production"

export function adapterMode(): "sandbox" | "live" {
  if (isProductionLock()) return "live"
  if (env("PADDLE_ENV") === "live" && env("PADDLE_CLIENT_TOKEN")) return "live"
  return "sandbox"
}

export function openCheckout(input: { priceId: string; method: string }):
  | { ok: false; error: string }
  | { ok: true; mode: "sandbox"; method: CheckoutMethod; label: string; tier: string; workspaceQuota: number; conversationQuota: number } {
  if (isProductionLock()) {
    return { ok: false, error: "sandbox Paddle is disabled in production" }
  }
  if (adapterMode() === "live") {
    return { ok: false, error: "live checkout is not called from this build" }
  }
  const method = CHECKOUT_METHODS.find((item) => item.id === input.method)
  const plan = planByPrice(input.priceId)
  if (!method || !plan) return { ok: false, error: "unknown checkout" }
  return {
    ok: true,
    mode: "sandbox",
    method: method.id,
    label: method.label,
    tier: plan.name,
    workspaceQuota: plan.workspaces,
    conversationQuota: plan.conversations,
  }
}

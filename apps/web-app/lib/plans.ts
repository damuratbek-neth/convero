import { env } from "./env"

export type Plan = {
  id: string
  name: string
  monthlyCents: number
  priceEnv: string
  fallbackPriceId: string
  workspaces: number
  conversations: number
}

export const PLANS: Plan[] = [
  { id: "starter", name: "Starter", monthlyCents: 4900, priceEnv: "PADDLE_PRICE_STARTER", fallbackPriceId: "pri_mock_starter", workspaces: 1, conversations: 2000 },
  { id: "pro", name: "Pro", monthlyCents: 12900, priceEnv: "PADDLE_PRICE_PRO", fallbackPriceId: "pri_mock_pro", workspaces: 3, conversations: 10000 },
  { id: "scale", name: "Scale", monthlyCents: 24900, priceEnv: "PADDLE_PRICE_SCALE", fallbackPriceId: "pri_mock_scale", workspaces: 8, conversations: 40000 },
  { id: "agency-core", name: "Agency Core", monthlyCents: 34900, priceEnv: "PADDLE_PRICE_AGENCY_CORE", fallbackPriceId: "pri_mock_agency_core", workspaces: 25, conversations: 100000 },
  { id: "agency-scale", name: "Agency Scale", monthlyCents: 69900, priceEnv: "PADDLE_PRICE_AGENCY_SCALE", fallbackPriceId: "pri_mock_agency_scale", workspaces: 80, conversations: 400000 },
]

export function priceId(plan: Plan): string {
  return env(plan.priceEnv) || plan.fallbackPriceId
}

export function planByPrice(id: string): Plan | undefined {
  return PLANS.find((plan) => priceId(plan) === id)
}

export const CHECKOUT_METHODS = [
  { id: "card", label: "Card" },
  { id: "apple_pay_express", label: "Apple Pay Express" },
  { id: "google_pay_express", label: "Google Pay Express" },
  { id: "pix_automatico", label: "Pix Automático" },
  { id: "mada", label: "Mada" },
] as const

export type CheckoutMethod = (typeof CHECKOUT_METHODS)[number]["id"]

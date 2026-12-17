import { PricingTable } from "../../components/pricing"
import { PLANS, priceId } from "../../lib/plans"

export const dynamic = "force-dynamic"

export default function PricingPage() {
  const plans = PLANS.map((plan) => ({ name: plan.name, cents: plan.monthlyCents, priceId: priceId(plan) }))
  return (
    <main>
      <h1>Pricing</h1>
      <PricingTable plans={plans} />
    </main>
  )
}

import { CheckoutForm } from "../../../components/checkout"
import { PLANS, priceId } from "../../../lib/plans"

export const dynamic = "force-dynamic"

export default function CheckoutPage() {
  const plans = PLANS.map((plan) => ({ name: plan.name, priceId: priceId(plan) }))
  return (
    <section>
      <h1>Checkout</h1>
      <p>Sandbox adapter. Card data stays in the browser test double and is not sent to Paddle.</p>
      <CheckoutForm plans={plans} />
    </section>
  )
}

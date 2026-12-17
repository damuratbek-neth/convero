# Monetization

CONVERO bills in fiat through Paddle Billing. Paddle is the merchant of record.

Markup on Meta fees is 0%.

| Tier | Price |
| --- | --- |
| 1 | $49 |
| 2 | $129 |
| 3 | $249 |
| 4 | $349 |
| 5 | $699 |

Prices are US dollars. The Postgres check on `paddle_subscriptions` allows those five amounts and rejects a non-zero Meta fee markup. The schema does not store crypto assets.

Paddle acceptable use (April 2026) applies to the product, the docs, and comments: zero bulk messaging, zero WhatsApp broadcasts, zero cold outreach, and zero automatic direct messages.

This file is the monetization note. Genesis does not call Paddle and does not render a pricing screen.

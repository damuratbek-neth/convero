import type { Metadata } from "next"
import type { ReactNode } from "react"
import { RegisterSW } from "../components/register-sw"
import "./globals.css"

export const metadata: Metadata = {
  title: "Convero",
  description: "B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS",
  manifest: "/manifest.webmanifest",
}

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <header>
          <nav>
            <a href="/">Convero</a>
            <a href="/pricing">Pricing</a>
            <a href="/privacy">Privacy</a>
            <a href="/terms">Terms</a>
            <a href="/refund-policy">Refunds</a>
            <a href="/data-deletion">Data deletion</a>
            <a href="/login">Sign in</a>
          </nav>
        </header>
        <RegisterSW />
        {children}
      </body>
    </html>
  )
}

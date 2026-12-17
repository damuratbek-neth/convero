import { env } from "./env"

export async function platformJSON<T>(path: string): Promise<T | null> {
  const base = env("PLATFORM_URL")
  if (!base) return null
  const response = await fetch(`${base}${path}`, { cache: "no-store" })
  if (!response.ok) return null
  return (await response.json()) as T
}

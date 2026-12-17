const ALPHABET = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
const EXACT = ["fbclid", "gclid", "gbraid", "wbraid", "ttclid"] as const

export const WINDOW_MS = 180_000

export function refToken(seed: string): string {
  let hash = 2166136261
  for (let index = 0; index < seed.length; index += 1) {
    hash = (hash ^ seed.charCodeAt(index)) >>> 0
    hash = Math.imul(hash, 16777619) >>> 0
  }
  let token = ""
  for (let index = 0; index < 4; index += 1) {
    token += ALPHABET[(hash >>> (index * 5)) & 31]
  }
  return token
}

export function parseClicks(query: string): Record<string, string> {
  const found: Record<string, string> = {}
  for (const part of query.split("&")) {
    if (!part.includes("=")) continue
    const [key, value] = part.split("=", 2)
    if (!key) continue
    if ((EXACT as readonly string[]).includes(key) || key.startsWith("utm_")) {
      found[key] = value ?? ""
    }
  }
  return found
}

export function readCookie(header: string, name: string): string {
  for (const part of header.split("; ")) {
    if (part.startsWith(`${name}=`)) {
      return decodeURIComponent(part.slice(name.length + 1))
    }
  }
  return ""
}

export function injectRef(href: string, token: string): string {
  let url: URL
  try {
    url = new URL(href)
  } catch {
    return href
  }
  const host = url.hostname.toLowerCase()
  if (host !== "wa.me" && host !== "ig.me") return href
  const marker = `[Ref: #${token}]`
  const text = url.searchParams.get("text") ?? ""
  if (!text.includes(marker)) {
    url.searchParams.set("text", text ? `${text} ${marker}` : marker)
  }
  return url.toString()
}

export interface Fingerprint {
  at: number
  country: string
  device: string
  ref: string
}

export function fallbackMatch(saved: Fingerprint, seen: Fingerprint): boolean {
  if (seen.ref && seen.ref === saved.ref) return true
  if (!saved.country || !saved.device) return false
  if (seen.country !== saved.country || seen.device !== saved.device) return false
  return Math.abs(seen.at - saved.at) <= WINDOW_MS
}

export function sessionCookie(value: string): string {
  return `cv_attr=${encodeURIComponent(value)}; HttpOnly; Secure; Path=/; Max-Age=180; SameSite=Lax`
}

// cv_attr and _fbc are HttpOnly; Secure; SameSite=Lax.
// cv_ref is Secure; SameSite=Lax and is not HttpOnly, because the tag must read it to stamp links.
export function refCookie(token: string): string {
  return `cv_ref=${encodeURIComponent(token)}; Secure; Path=/; Max-Age=180; SameSite=Lax`
}

export function fbcValue(epochMs: number, fbclid: string): string {
  return `fb.1.${epochMs}.${fbclid}`
}

export function fbcCookie(value: string): string {
  return `_fbc=${encodeURIComponent(value)}; HttpOnly; Secure; Path=/; Max-Age=7776000; SameSite=Lax`
}

export function edgeCookies(sessionValue: string, ref: string, fbc: string): string[] {
  const cookies = [sessionCookie(sessionValue), refCookie(ref)]
  if (fbc) cookies.push(fbcCookie(fbc))
  return cookies
}

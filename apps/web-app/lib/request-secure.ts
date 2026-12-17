export function requestIsSecure(request: Request): boolean {
  if (request.url.startsWith("https:")) return true
  const forwarded = request.headers.get("x-forwarded-proto") ?? ""
  return forwarded.split(",")[0]?.trim().toLowerCase() === "https"
}

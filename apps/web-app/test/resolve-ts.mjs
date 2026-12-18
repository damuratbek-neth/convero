export async function resolve(specifier, context, next) {
  if (specifier.startsWith(".") && !specifier.endsWith(".ts") && !specifier.endsWith(".js") && !specifier.endsWith(".mjs")) {
    return next(`${specifier}.ts`, context)
  }
  return next(specifier, context)
}

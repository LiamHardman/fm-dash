/**
 * The user's desktop OS, for OS-specific help ('windows' | 'mac'), or null when unknown.
 * Prefers User-Agent Client Hints, falling back to the legacy platform/userAgent strings.
 */
export function detectOs(nav = globalThis.navigator) {
  const platform = (
    nav?.userAgentData?.platform ||
    nav?.platform ||
    nav?.userAgent ||
    ''
  ).toLowerCase()
  if (platform.includes('win')) return 'windows'
  if (platform.includes('mac')) return 'mac'
  return null
}

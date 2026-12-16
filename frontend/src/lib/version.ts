/** The version shown next to the logo (issue #232): the running server's,
 * as "v0.88.0"; null while unknown and for a development build ("dev"). */
export function shownVersion(v: string | undefined): string | null {
  return v && /^\d+\.\d+\.\d+$/.test(v) ? `v${v}` : null
}

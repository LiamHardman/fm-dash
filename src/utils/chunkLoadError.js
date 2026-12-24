// What Chrome, Firefox, Safari and Vite (for a chunk's CSS) say when lazily loaded code can't be
// downloaded.
const MESSAGES =
  /Failed to fetch dynamically imported module|error loading dynamically imported module|Importing a module script failed|Unable to preload CSS/i

/**
 * Whether an error is a failed download of the app's own code: typically a tab left open while a
 * new version was deployed, whose old files are gone. Only reloading the page fixes that.
 */
export const isChunkLoadError = (error) => MESSAGES.test(error?.message ?? '')

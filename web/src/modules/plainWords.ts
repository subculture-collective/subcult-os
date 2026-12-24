/** Turns a status or type of the API into words: `under_review` becomes “Under review”. */
export function plainWords(code: string) {
  const words = code.replace(/[._]+/g, ' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}

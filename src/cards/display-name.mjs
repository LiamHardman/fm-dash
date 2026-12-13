// Surname particles kept with the last name: "Kevin De Bruyne" -> "De Bruyne".
// This is an explicit list because a length rule would also keep short given names.
const PARTICLES = new Set([
  'abou', 'abu', 'af', 'ait', 'al', 'bin', 'bint', 'da', 'das', 'de', 'degli', 'dei', 'del', 'della', 'den',
  'der', 'des', 'di', 'do', 'dos', 'du', 'el', 'het', 'la', 'las', 'le', 'lo', 'los', 'mac', 'op', 'saint', 'santa',
  'st', 't', 'te', 'ten', 'ter', 'van', 'vom', 'von', 'zu', 'zum', 'zur',
]);
// Particles that are also everyday first names, so they only count after another word:
// "Wissam Ben Yedder" -> "Ben Yedder", but "Ben White" -> "White".
const NON_LEADING_PARTICLES = new Set(['ben']);
// Suffixes that mean nothing alone: "Vinícius Júnior" must not become "Júnior".
const SUFFIXES = new Set(['jr', 'junior', 'sr', 'ii', 'iii', 'iv']);

const normalise = word => word.normalize('NFD').replace(/[\u0300-\u036f.'’]/g, '').toLowerCase();

/** The name printed on a card: the last name plus any particles directly before it. */
export function cardDisplayName(value) {
  const words = String(value ?? '').trim().split(/\s+/);
  let start = words.length - 1;
  if (start > 0 && SUFFIXES.has(normalise(words[start]))) start--;
  while (start > 0) {
    const previous = normalise(words[start - 1]);
    const isParticle = NON_LEADING_PARTICLES.has(previous) ? start > 1 : PARTICLES.has(previous);
    if (!isParticle) break;
    start--;
  }
  return words.slice(start).join(' ');
}

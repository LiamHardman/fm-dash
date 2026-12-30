// The ends of the age filter stand for "any age".
export const MIN_AGE = 15
export const MAX_AGE = 50

export const FM_ATTRIBUTE_KEYS = [
  // Technical
  ...['Cor', 'Cro', 'Dri', 'Fin', 'Fir', 'Fre', 'Hea', 'Lon', 'L Th', 'Mar', 'Pas', 'Pen'],
  ...['Tck', 'Tec'],
  // Mental
  ...['Agg', 'Ant', 'Bra', 'Cmp', 'Cnt', 'Dec', 'Det', 'Fla', 'Ldr', 'OtB', 'Pos', 'Tea'],
  ...['Vis', 'Wor'],
  // Physical
  ...['Acc', 'Agi', 'Bal', 'Jum', 'Nat', 'Pac', 'Sta', 'Str'],
  // Goalkeeping
  ...['Aer', 'Cmd', 'Com', 'Ecc', 'Han', 'Kic', '1v1', 'Pun', 'Ref', 'TRO', 'Thr'],
]

/** The filter key holding an FM attribute's minimum, e.g. 'L Th' -> 'minLTh'. */
export const attributeFilterKey = (attribute) => `min${attribute.replace(/[\s()]+/g, '')}`

const NO_CLUB = new Set(['-', 'Free Agent', 'Unattached'])

/** Whether a player is a free agent. Whole names only: some clubs are called "Free Agents FC". */
export const hasNoClub = ({ club }) => !club || NO_CLUB.has(club)

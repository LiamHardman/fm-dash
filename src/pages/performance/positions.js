// Position groups offered by the Performance page, as the short positions they cover.
export const POSITION_GROUPS = {
  Goalkeeper: ['GK'],
  Defender: ['DC', 'DR', 'DL', 'WBR', 'WBL'],
  Midfielder: ['DM', 'MC', 'MR', 'ML'],
  Attacker: ['AMC', 'AMR', 'AML', 'ST'],
}

export const OUTFIELD_GROUPS = ['Defender', 'Midfielder', 'Attacker']

export const OUTFIELD_POSITIONS = [
  { label: 'Centre-back (DC)', value: 'DC' },
  { label: 'Right-back (DR)', value: 'DR' },
  { label: 'Left-back (DL)', value: 'DL' },
  { label: 'Right wing-back (WBR)', value: 'WBR' },
  { label: 'Left wing-back (WBL)', value: 'WBL' },
  { label: 'Defensive midfielder (DM)', value: 'DM' },
  { label: 'Central midfielder (MC)', value: 'MC' },
  { label: 'Right midfielder (MR)', value: 'MR' },
  { label: 'Left midfielder (ML)', value: 'ML' },
  { label: 'Attacking midfielder (AMC)', value: 'AMC' },
  { label: 'Right winger (AMR)', value: 'AMR' },
  { label: 'Left winger (AML)', value: 'AML' },
  { label: 'Striker (ST)', value: 'ST' },
]

// What each tab of the Performance page shows. A category's leaders are the stats the Explorer
// ranks; the Table and the player summary show all of its stats.

const PER_90 = '/90'

const STATS = {
  'Gls/90': { name: 'Goals', unit: PER_90 },
  'xG/90': { name: 'xG', unit: PER_90 },
  'Shot/90': { name: 'Shots', unit: PER_90 },
  'ShT/90': { name: 'On target', unit: PER_90 },
  'Conv %': { name: 'Conversion', unit: '%' },
  'Drb/90': { name: 'Dribbles', unit: PER_90 },
  'Asts/90': { name: 'Assists', unit: PER_90 },
  'xA/90': { name: 'xA', unit: PER_90 },
  'K Ps/90': { name: 'Key passes', unit: PER_90 },
  'Pas %': { name: 'Pass rate', unit: '%' },
  'Pr passes/90': { name: 'Prog. passes', unit: PER_90 },
  'Ps C/90': { name: 'Passes completed', unit: PER_90 },
  'CRS A/90': { name: 'Crosses attempted', unit: PER_90 },
  'Cr C/90': { name: 'Crosses', unit: PER_90 },
  'Tck/90': { name: 'Tackles', unit: PER_90 },
  'Tck R': { name: 'Tackle rate', unit: '%' },
  'Int/90': { name: 'Interceptions', unit: PER_90 },
  'Hdrs W/90': { name: 'Headers won', unit: PER_90 },
  'Aer A/90': { name: 'Aerial challenges', unit: PER_90 },
  'K Hdrs/90': { name: 'Key headers', unit: PER_90 },
  'Clr/90': { name: 'Clearances', unit: PER_90 },
  'Pres A/90': { name: 'Pressures attempted', unit: PER_90 },
  'Pres C/90': { name: 'Pressures won', unit: PER_90 },
  'Poss Won/90': { name: 'Poss. won', unit: PER_90 },
  'Dist/90': { name: 'Distance', unit: PER_90 },
  'Sprints/90': { name: 'Sprints', unit: PER_90 },
  'Sv %': { name: 'Save rate', unit: '%' },
  'xGP/90': { name: 'xG prevented', unit: PER_90 },
  'Con/90': { name: 'Conceded', unit: PER_90, lowerIsBetter: true },
  'Clean Sheets': { name: 'Clean sheets', unit: '' },
}

const stat = (key) => ({ key, ...STATS[key] })

// Corner labels describe the plot as drawn, where better is always up and to the right: an axis
// whose stat is better when lower is reversed.
const chart = (title, x, y, [topLeft, topRight, bottomLeft, bottomRight]) => ({
  title,
  x: stat(x),
  y: stat(y),
  corners: { topLeft, topRight, bottomLeft, bottomRight },
})

const category = ({ stats, leaders, ...rest }) => ({
  ...rest,
  stats: stats.map(stat),
  leaders: leaders.map(stat),
})

export const CATEGORIES = [
  category({
    id: 'attacking',
    label: 'Attacking',
    positions: ['Attacker'],
    leaders: ['Gls/90', 'xG/90', 'Shot/90', 'Conv %'],
    stats: ['Gls/90', 'xG/90', 'Shot/90', 'ShT/90', 'Conv %', 'Drb/90'],
    charts: [
      chart('Goals against xG', 'xG/90', 'Gls/90', ['Clinical', 'Elite', 'Low threat', 'Wasteful']),
      chart('Shot volume against conversion', 'Shot/90', 'Conv %', [
        'Selective',
        'Elite',
        'Limited threat',
        'Inefficient volume',
      ]),
    ],
  }),
  category({
    id: 'passing',
    label: 'Passing',
    positions: ['Midfielder'],
    leaders: ['Asts/90', 'xA/90', 'K Ps/90', 'Pas %'],
    stats: ['Asts/90', 'xA/90', 'K Ps/90', 'Pas %', 'Pr passes/90', 'Cr C/90'],
    charts: [
      chart('Assists against xA', 'xA/90', 'Asts/90', [
        'Fortunate',
        'Elite creator',
        'Limited',
        'Unlucky',
      ]),
      chart('Key passes against assists', 'K Ps/90', 'Asts/90', [
        'Clinical',
        'Elite creator',
        'Limited',
        'Wasteful',
      ]),
      chart('Progression against accuracy', 'Pr passes/90', 'Pas %', [
        'Safe',
        'Accurate and progressive',
        'Limited',
        'Risky',
      ]),
      chart('Pass volume against accuracy', 'Ps C/90', 'Pas %', [
        'Accurate',
        'Elite passer',
        'Limited',
        'Volume passer',
      ]),
      chart('Crosses attempted against completed', 'CRS A/90', 'Cr C/90', [
        'Selective',
        'Elite crosser',
        'Limited',
        'Volume crosser',
      ]),
      chart('Crosses attempted against xA', 'CRS A/90', 'xA/90', [
        'Creates without crossing',
        'Elite crosser',
        'Limited',
        'Volume crosser',
      ]),
    ],
  }),
  category({
    id: 'defending',
    label: 'Defending',
    positions: ['Defender'],
    leaders: ['Tck/90', 'Int/90', 'Hdrs W/90', 'Pres C/90'],
    stats: ['Tck/90', 'Int/90', 'Hdrs W/90', 'Clr/90', 'Pres C/90', 'Poss Won/90'],
    charts: [
      chart('Tackles against interceptions', 'Tck/90', 'Int/90', [
        'Interceptor',
        'Elite defender',
        'Limited',
        'Tackler',
      ]),
      chart('Tackles against tackle rate', 'Tck/90', 'Tck R', [
        'Conservative',
        'Elite ball-winner',
        'Passive',
        'Reckless',
      ]),
      chart('Pressures won against possession won', 'Pres C/90', 'Poss Won/90', [
        'Positional winner',
        'Effective presser',
        'Low activity',
        'Ineffective presser',
      ]),
      chart('Pressures attempted against possession won', 'Pres A/90', 'Poss Won/90', [
        'Selective presser',
        'Elite presser',
        'Limited',
        'Ineffective presser',
      ]),
      chart('Aerial challenges against headers won', 'Aer A/90', 'Hdrs W/90', [
        'Selective winner',
        'Elite in the air',
        'Limited',
        'Ineffective',
      ]),
      chart('Key headers against clearances', 'K Hdrs/90', 'Clr/90', [
        'Clearance specialist',
        'Elite aerial defender',
        'Limited',
        'Selective header',
      ]),
      chart('Distance against sprints', 'Dist/90', 'Sprints/90', [
        'Sprinter',
        'Elite work rate',
        'Limited movement',
        'Endurance runner',
      ]),
      chart('Distance against pressures', 'Dist/90', 'Pres A/90', [
        'Economical presser',
        'Elite intensity',
        'Limited intensity',
        'Endurance runner',
      ]),
    ],
  }),
  category({
    id: 'goalkeeping',
    label: 'Goalkeeping',
    positions: ['Goalkeeper'],
    leaders: ['Sv %', 'xGP/90', 'Con/90', 'Clean Sheets'],
    stats: ['Sv %', 'xGP/90', 'Con/90', 'Clean Sheets'],
    charts: [
      chart('Goals conceded against save rate', 'Con/90', 'Sv %', [
        'Busy and effective',
        'Elite',
        'Struggling',
        'Protected',
      ]),
      chart('xG prevented against conceded', 'xGP/90', 'Con/90', [
        'Protected',
        'Elite shot-stopper',
        'Limited impact',
        'Exposed',
      ]),
    ],
  }),
]

// The attributes of a player as Football Manager groups, names and explains them.

export const ATTRIBUTE_NAMES = {
  Cor: 'Corners',
  Cro: 'Crossing',
  Dri: 'Dribbling',
  Fin: 'Finishing',
  Fir: 'First Touch',
  Fre: 'Free Kick Taking',
  Hea: 'Heading',
  Lon: 'Long Shots',
  'L Th': 'Long Throws',
  Mar: 'Marking',
  Pas: 'Passing',
  Pen: 'Penalty Taking',
  Tck: 'Tackling',
  Tec: 'Technique',
  Agg: 'Aggression',
  Ant: 'Anticipation',
  Bra: 'Bravery',
  Cmp: 'Composure',
  Cnt: 'Concentration',
  Dec: 'Decisions',
  Det: 'Determination',
  Fla: 'Flair',
  Ldr: 'Leadership',
  OtB: 'Off the Ball',
  Pos: 'Positioning',
  Tea: 'Teamwork',
  Vis: 'Vision',
  Wor: 'Work Rate',
  Acc: 'Acceleration',
  Agi: 'Agility',
  Bal: 'Balance',
  Jum: 'Jumping Reach',
  Nat: 'Natural Fitness',
  Pac: 'Pace',
  Sta: 'Stamina',
  Str: 'Strength',
  Aer: 'Aerial Reach',
  Cmd: 'Command of Area',
  Com: 'Communication',
  Ecc: 'Eccentricity',
  Han: 'Handling',
  Kic: 'Kicking',
  '1v1': 'One on Ones',
  Pun: 'Punching (Tendency)',
  Ref: 'Reflexes',
  TRO: 'Rushing Out (Tendency)',
  Thr: 'Throwing',
}

export const ATTRIBUTE_DESCRIPTIONS = {
  // Technical Attributes
  Cor: 'Ability to deliver effective corner kicks with accuracy and technique',
  Cro: 'Quality of crosses from wide positions, affecting accuracy and delivery timing',
  Dri: 'Skill in close ball control while running, beating opponents in 1v1 situations',
  Fin: 'Composure and ability to score when presented with goal-scoring opportunities',
  Fir: 'Quality of the first touch when receiving the ball under pressure',
  Fre: 'Ability to score or create chances from free kick situations',
  Hea: 'Effectiveness when using the head to win aerial duels and score goals',
  Lon: 'Ability to score or create chances from shots taken outside the penalty area',
  'L Th': 'Capability to throw the ball long distances accurately from throw-in situations',
  Mar: 'Defensive positioning and ability to track and stay close to opposing players',
  Pas: 'Accuracy and effectiveness of short and medium-range passing',
  Pen: 'Composure and technique when taking penalty kicks',
  Tck: 'Timing and success rate of defensive challenges and tackles',
  Tec: 'Overall technical ability with the ball, including touch and ball manipulation',

  // Mental Attributes
  Agg: 'Willingness to compete physically and commit to challenges',
  Ant: 'Ability to read the game and anticipate what will happen next',
  Bra: 'Courage when facing physical challenges or difficult situations',
  Cmp: 'Ability to remain calm under pressure and in high-stakes situations',
  Cnt: 'Mental focus and ability to maintain concentration throughout the match',
  Dec: 'Quality of decision-making in various game situations',
  Det: 'Drive and willingness to work hard and overcome obstacles',
  Fla: 'Creativity and unpredictability in play, ability to produce unexpected moments',
  Ldr: 'Ability to motivate teammates and take responsibility in crucial moments',
  OtB: 'Intelligence in finding space and making runs without the ball',
  Pos: 'Understanding of where to be positioned tactically and defensively',
  Tea: 'Willingness to work for the team and follow tactical instructions',
  Vis: 'Ability to spot and execute passes that others might not see',
  Wor: 'Stamina and willingness to maintain effort levels throughout the match',

  // Physical Attributes
  Acc: 'Speed of reaching maximum velocity from a standing start',
  Agi: 'Ability to change direction quickly and maintain balance during movement',
  Bal: 'Ability to maintain equilibrium and stay on feet when challenged',
  Jum: 'Height and timing achieved when jumping for aerial challenges',
  Nat: 'Inherent fitness level and resistance to fatigue and injury',
  Pac: 'Maximum running speed when in full sprint',
  Sta: 'Ability to maintain physical performance throughout the entire match',
  Str: 'Physical power for winning challenges and holding off opponents',

  // Goalkeeping Attributes
  Aer: 'Ability to deal with high balls and crosses in the penalty area',
  Cmd: 'Presence and ability to organize the defense and claim crosses',
  Com: 'Effectiveness in communicating with defenders and organizing the backline',
  Ecc: 'Unpredictability in decision-making and unconventional actions',
  Han: 'Security when catching and holding onto the ball',
  Kic: 'Power and accuracy when distributing the ball with kicks',
  '1v1': 'Ability to save in one-on-one situations with attackers',
  Pun: 'Tendency to punch the ball away rather than catch it',
  Ref: 'Speed of reaction when making saves',
  TRO: 'Tendency to rush out of goal to close down attackers',
  Thr: 'Accuracy and effectiveness when throwing the ball to teammates',
}

export const TECHNICAL_ATTRIBUTES = [
  'Cor',
  'Cro',
  'Dri',
  'Fin',
  'Fir',
  'Fre',
  'Hea',
  'Lon',
  'L Th',
  'Mar',
  'Pas',
  'Pen',
  'Tck',
  'Tec',
]
export const MENTAL_ATTRIBUTES = [
  'Agg',
  'Ant',
  'Bra',
  'Cmp',
  'Cnt',
  'Dec',
  'Det',
  'Fla',
  'Ldr',
  'OtB',
  'Pos',
  'Tea',
  'Vis',
  'Wor',
]
export const PHYSICAL_ATTRIBUTES = ['Acc', 'Agi', 'Bal', 'Jum', 'Nat', 'Pac', 'Sta', 'Str']
export const GOALKEEPING_ATTRIBUTES = [
  'Aer',
  'Cmd',
  'Com',
  'Ecc',
  'Fir',
  'Han',
  'Kic',
  '1v1',
  'Pas',
  'Pun',
  'Ref',
  'TRO',
  'Thr',
]
/** The technical attributes that the game lists under a heading of their own. */
export const SET_PIECE_ATTRIBUTES = ['Cor', 'Fre', 'L Th', 'Pen']

/** The columns of a player's attributes, each with its groups from top to bottom, as in the game. */
export function attributeColumns(isGoalkeeper) {
  return [
    isGoalkeeper
      ? [{ name: 'Goalkeeping', keys: GOALKEEPING_ATTRIBUTES }]
      : [
          {
            name: 'Technical',
            keys: TECHNICAL_ATTRIBUTES.filter((key) => !SET_PIECE_ATTRIBUTES.includes(key)),
          },
          { name: 'Set Pieces', keys: SET_PIECE_ATTRIBUTES },
        ],
    [{ name: 'Mental', keys: MENTAL_ATTRIBUTES }],
    [{ name: 'Physical', keys: PHYSICAL_ATTRIBUTES }],
  ].map((groups) => ({ name: groups[0].name, groups }))
}

/** The stats on a player's card, and the attributes they are made of. */
export const OUTFIELD_CARD_STATS = {
  PAC: 'Based on Acceleration, Pace, and Agility',
  SHO: 'Based on Finishing, Long Shots, Penalties, Heading, Composure, Technique, Anticipation, Decisions, and Flair',
  PAS: 'Based on Passing, Vision, Crossing, Technique, Free Kicks, Teamwork, Decisions, First Touch, Corners, and Off the Ball',
  DRI: 'Based on Dribbling, First Touch, Technique, Flair, Composure, and Off the Ball',
  DEF: 'Based on Marking, Tackling, Anticipation, Positioning, Heading, Concentration, Decisions, Composure, Bravery, Aggression, and Work Rate',
  PHY: 'Based on Strength, Stamina, Natural Fitness, Jumping Reach, Aggression, Bravery, Work Rate, and Balance',
}
export const GOALKEEPER_CARD_STATS = {
  DIV: 'Based on Aerial Reach, Reflexes, One on Ones, Agility, and Handling',
  HAN: 'Based on Handling, Command of Area, Composure, and Concentration',
  REF: 'Based on Reflexes, Anticipation, One on Ones, and Concentration',
  KIC: 'Based on Kicking, Throwing, Technique, Vision, and Passing',
  SPD: 'Based on Acceleration, Pace, and Rushing Out Tendency',
  POS: 'Based on Positioning, Command of Area, Anticipation, Decisions, Rushing Out Tendency, Concentration, and Communication',
}

/**
 * The value to show for an attribute, or undefined when the player does not have it. An
 * attribute that is not fully scouted has a range such as "10-14", or "-" when unknown.
 */
export function getAttributeText(player, key, showRanges) {
  const raw = player?.attributes?.[key]
  if (raw === undefined) return undefined
  if (raw === '-') return '?'
  if (showRanges && String(raw).includes('-')) return raw
  return player.numericAttributes?.[key] ?? raw
}

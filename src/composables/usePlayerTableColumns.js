import { computed, toValue } from 'vue'
import { caLabel } from '../utils/caSource.js'
import { HIDDEN_ATTRIBUTES } from '../utils/hiddenAttributes.js'
import { INTEREST_HINT } from '../utils/interest.js'
import { HIDDEN_FIELD_PREFIX } from '../utils/playerSorting.js'

/**
 * @param caSource getter/ref of 'save' | 'estimated' (see utils/caSource.js); labels the CA
 *   column. PA exists only for 'save'.
 * @param hiddenAttributesAvailable getter/ref: the Settings toggle is on and the Dataset has
 *   hidden attributes; adds 13 optional columns (`optional: true`, hidden until picked).
 * @param infAvailable getter/ref: some player carries Inf flags; adds the Inf chip column.
 * @param showPA getter/ref: the Settings PA toggle; adds the PA column, after CA, for save
 *   Datasets.
 * @param showLoanEnd getter/ref: adds the Loan ends column after the club, for a list of
 *   loaned-out players.
 * @param interestAvailable getter/ref: some player's interest in joining is known; adds its
 *   column after the wage.
 * @param contractsAvailable getter/ref: the end of some player's contract is known; adds the
 *   column of the time left, after the wage.
 * @param showTrend getter/ref: adds the Progress column, whose place is before the name.
 */
export function usePlayerTableColumns(
  isGoalkeeperView,
  showValueScore,
  showCA,
  caSource,
  hiddenAttributesAvailable,
  infAvailable,
  showPA,
  showLoanEnd,
  showTrend,
  interestAvailable,
  contractsAvailable
) {
  // Base widths in px; fillColumnWidths turns them into CSS for the columns on show.
  const nameColumn = { width: 200, style: 'overflow: hidden;' }
  const ageColumn = { width: 48, style: 'text-align: center; white-space: nowrap;' }
  const positionColumn = { width: 128, style: 'overflow: hidden;' }
  const clubColumn = {
    width: 158,
    style: 'white-space: nowrap; overflow: hidden; text-overflow: ellipsis;',
  }
  const moneyColumn = { width: 94, style: 'text-align: right; white-space: nowrap;' }
  const overallColumn = { width: 84, style: 'text-align: center; white-space: nowrap;' }
  const fifaStatColumn = { width: 48, style: 'text-align: center; white-space: nowrap;' }
  const widerFifaStatColumn = { width: 60, style: 'text-align: center; white-space: nowrap;' }
  const textColumn = {
    width: 120,
    style: 'white-space: nowrap; overflow: hidden; text-overflow: ellipsis;',
  }
  const nationalityColumn = {
    width: 128,
    style: 'white-space: nowrap; overflow: hidden; text-overflow: ellipsis;',
  }

  const baseColumnDefinitions = {
    name: {
      name: 'name',
      label: 'Name',
      field: 'name',
      sortable: true,
      align: 'left',
      ...nameColumn,
    },
    age: {
      name: 'age',
      label: 'Age',
      field: 'age',
      sortable: true,
      align: 'center',
      ...ageColumn,
    },
    position: {
      name: 'position',
      label: 'Position',
      field: 'position',
      sortable: true,
      align: 'left',
      ...positionColumn,
    },
    club: {
      name: 'club',
      label: 'Club',
      field: 'club',
      sortable: true,
      align: 'left',
      ...clubColumn,
    },
    loanEnd: {
      name: 'loanEnd',
      label: 'Loan ends',
      field: 'loanEnd', // an ISO date, so it sorts as text
      sortable: true,
      align: 'left',
      width: 96,
      style: 'white-space: nowrap;',
    },
    transfer_value: {
      name: 'transfer_value',
      label: 'Value',
      field: 'transfer_value',
      sortable: true,
      align: 'right',
      sortField: 'transferValueAmount',
      ...moneyColumn,
    },
    wage: {
      name: 'wage',
      label: 'Salary',
      field: 'wage',
      sortable: true,
      align: 'right',
      sortField: 'wageAmount',
      ...moneyColumn,
    },
    contract: {
      name: 'contract',
      label: 'Contract',
      tooltip: 'Time left on the contract',
      field: 'contractEnd', // an ISO date, so it sorts as text
      sortable: true,
      align: 'left',
      width: 84,
      style: 'white-space: nowrap;',
    },
    interest: {
      name: 'interest',
      label: 'Interest',
      tooltip: `Interest in joining. ${INTEREST_HINT}`,
      field: 'interest',
      sortable: true,
      align: 'left',
      width: 84,
      style: 'white-space: nowrap;',
    },
    Overall: {
      name: 'Overall',
      label: 'Overall',
      field: 'Overall',
      sortable: true,
      align: 'center',
      isOverallStat: true,
      ...overallColumn,
    },
    CA: {
      name: 'CA',
      label: 'CA',
      field: 'ca',
      sortable: true,
      align: 'center',
      isOverallStat: true,
      gaugeMax: 200,
      ...overallColumn,
    },
    PA: {
      name: 'PA',
      label: 'PA',
      field: 'pa',
      sortable: true,
      align: 'center',
      isOverallStat: true,
      gaugeMax: 200,
      ...overallColumn,
    },
    valueScore: {
      name: 'valueScore',
      label: 'Value Score',
      field: 'valueScore',
      sortable: true,
      align: 'center',
      isValueScore: true,
      ...overallColumn,
    },
    personality: {
      name: 'personality',
      label: 'Personality',
      field: 'personality',
      sortable: true,
      align: 'left',
      ...textColumn,
    },
    media_handling: {
      name: 'media_handling',
      label: 'Media Desc.',
      field: 'media_handling',
      sortable: true,
      align: 'left',
      ...textColumn,
    },
    nationality_display: {
      name: 'nationality_display',
      label: 'Nationality',
      field: 'nationality',
      sortable: true,
      align: 'left',
      ...nationalityColumn,
    },
  }

  const allFifaStatDefinitions = {
    GK: {
      name: 'GK',
      label: 'GK',
      field: 'gk',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    DIV: {
      name: 'DIV',
      label: 'DIV',
      field: 'div',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    HAN: {
      name: 'HAN',
      label: 'HAN',
      field: 'han',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    REF: {
      name: 'REF',
      label: 'REF',
      field: 'ref',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    KIC: {
      name: 'KIC',
      label: 'KIC',
      field: 'kic',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    SPD: {
      name: 'SPD',
      label: 'SPD',
      field: 'spd',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    POS: {
      name: 'POS',
      label: 'POS',
      field: 'pos',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    PAC: {
      name: 'PAC',
      label: 'PAC',
      field: 'pac',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    SHO: {
      name: 'SHO',
      label: 'SHO',
      field: 'sho',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    PAS: {
      name: 'PAS',
      label: 'PAS',
      field: 'pas',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    DRI: {
      name: 'DRI',
      label: 'DRI',
      field: 'dri',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    DEF: {
      name: 'DEF',
      label: 'DEF',
      field: 'def',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    PHY: {
      name: 'PHY',
      label: 'PHY',
      field: 'phy',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...fifaStatColumn,
    },
    TotalStats: {
      name: 'TotalStats',
      label: 'Total',
      field: 'totalStats',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      ...widerFifaStatColumn,
    },
    MBR: {
      name: 'MBR',
      label: 'MBR',
      field: 'mbr',
      sortable: true,
      align: 'center',
      isFifaStat: true,
      gaugeMax: 100,
      ...widerFifaStatColumn,
    },
  }

  const currentColumns = computed(() => {
    const newOrderBase = [
      baseColumnDefinitions.name,
      baseColumnDefinitions.age,
      baseColumnDefinitions.position,
      baseColumnDefinitions.club,
      ...(toValue(showLoanEnd) ? [baseColumnDefinitions.loanEnd] : []),
      baseColumnDefinitions.transfer_value,
      baseColumnDefinitions.wage,
      ...(toValue(contractsAvailable) ? [baseColumnDefinitions.contract] : []),
      ...(toValue(interestAvailable) ? [baseColumnDefinitions.interest] : []),
      baseColumnDefinitions.Overall,
    ]

    // Add value score column if enabled
    if (toValue(showValueScore)) {
      newOrderBase.push(baseColumnDefinitions.valueScore)
    }

    // Add CA column if enabled in settings
    const caEnabled = typeof showCA === 'object' && showCA !== null ? showCA.value : showCA
    const source = toValue(caSource)
    if (caEnabled) newOrderBase.push({ ...baseColumnDefinitions.CA, label: caLabel(source) })
    // True PA exists only in save imports.
    if (toValue(showPA) && source === 'save') newOrderBase.push(baseColumnDefinitions.PA)

    const fifaColumnsInOrder = toValue(isGoalkeeperView)
      ? [
          allFifaStatDefinitions.DIV,
          allFifaStatDefinitions.HAN,
          allFifaStatDefinitions.REF,
          allFifaStatDefinitions.KIC,
          allFifaStatDefinitions.SPD,
          allFifaStatDefinitions.POS,
        ]
      : [
          allFifaStatDefinitions.PAC,
          allFifaStatDefinitions.SHO,
          allFifaStatDefinitions.PAS,
          allFifaStatDefinitions.DRI,
          allFifaStatDefinitions.DEF,
          allFifaStatDefinitions.PHY,
          allFifaStatDefinitions.TotalStats,
          allFifaStatDefinitions.MBR,
        ]

    // FM info flags (Inj, Loa, ...) right after the name, shown by default when present.
    if (toValue(infAvailable)) newOrderBase.splice(1, 0, infColumn)
    const hiddenColumns = toValue(hiddenAttributesAvailable) ? hiddenAttributeColumns : []
    if (toValue(showTrend)) newOrderBase.unshift(trendColumn)
    return [...newOrderBase, ...fifaColumnsInOrder, ...hiddenColumns]
  })

  const infColumn = {
    name: 'inf',
    label: 'Inf',
    field: 'inf',
    sortable: true, // by code string
    align: 'left',
    isInfFlags: true,
    width: 62,
    style: '',
  }

  const trendColumn = {
    name: 'trend',
    label: 'Progress',
    pickerLabel: 'Progress (left of the name)',
    pickerIcon: 'show_chart',
    tooltip: 'Overall over the last 6 months. Sorts by the change.',
    field: 'trend',
    sortable: true,
    align: 'left',
    isTrend: true,
    width: 107, // the graph (TrendSparkline.vue) and the cell's padding
    style: '',
  }

  // Hidden-attribute columns: opt-in (`optional`), shown as "Hidden: <name>" in the picker.
  const hiddenAttributeColumns = HIDDEN_ATTRIBUTES.map((name) => ({
    name: HIDDEN_FIELD_PREFIX + name,
    label: name,
    pickerLabel: `Hidden: ${name}`,
    pickerIcon: 'visibility',
    field: HIDDEN_FIELD_PREFIX + name,
    sortable: true,
    align: 'center',
    isOverallStat: true,
    gaugeMax: 20,
    optional: true,
    ...overallColumn,
  }))

  const getColumnLabel = (fieldName) => {
    const col = currentColumns.value.find((c) => c.name === fieldName)
    return col ? col.label : fieldName
  }

  const getSortFieldKey = (colName) => {
    const colDef = currentColumns.value.find((c) => c.name === colName)
    return colDef?.sortField || colDef?.field || colName
  }

  return {
    currentColumns,
    getColumnLabel,
    getSortFieldKey,
    baseColumnDefinitions,
    allFifaStatDefinitions,
  }
}

<template>
  <!-- Circular gauge for all per-stat columns -->
  <StatGauge
    v-if="column.isFifaStat || column.isOverallStat"
    :value="typeof displayValue === 'number' ? displayValue : (displayValue !== undefined && displayValue !== null ? Number(displayValue) : null)"
    :size="column.isOverallStat ? 40 : 32"
    :stroke-width="column.isOverallStat ? 3 : 2.5"
    :quiet="!column.isOverallStat"
    :max="column.gaugeMax || columnMaxValues[column.name] || 100"
  />

  <TrendSparkline v-else-if="column.isTrend" :values="displayValue?.values" :end="displayValue?.end" />

  <span v-else-if="column.performanceKey">{{ formatStat(column.performanceKey, displayValue ?? null) }}</span>

  <span v-else-if="column.isValueScore"
        :class="[getValueScoreClass(player.valueScore), 'attribute-value value-score-value modern-stat-badge']">
    {{ player.valueScore !== undefined && player.valueScore !== null
        ? Math.round(player.valueScore)
        : "-" }}
  </span>

  <span v-else-if="column.name === 'transfer_value' || column.name === 'wage'"
        :title="column.name === 'wage' && isEstimateText(player.wage) ? WAGE_ESTIMATE_HINT : null"
        :class="[getMoneyClass(player[column.sortField || column.field]), 'money-value']">
    {{ !player[column.field] ? '–' : formatDisplayCurrency(
        player[column.sortField || column.field],
        player[column.field]
      ) }}
  </span>

  <!-- FM info flags: one chip per code, tooltip from the code table -->
  <div v-else-if="column.isInfFlags" class="inf-cell">
    <span
      v-for="code in splitInfCodes(player.inf)"
      :key="code"
      :class="['inf-chip', `inf-chip--${code.toLowerCase()}`]"
    >
      {{ code }}<sup v-if="unconfirmedInfCodes.has(code)">?</sup>
      <q-tooltip>{{ describeInfCode(code) }}</q-tooltip>
    </span>
  </div>

  <!-- Name cell: flag inline + personality/media subtitle -->
  <div v-else-if="column.name === 'name'" class="name-cell">
    <div class="name-primary">
      <img
        v-if="player.nationalityIso"
        :src="`https://flagcdn.com/w40/${player.nationalityIso.toLowerCase()}.png`"
        :alt="player.nationality || 'Flag'"
        width="16"
        height="11"
        class="name-flag"
        @error="onFlagError($event, player)"
      />
      <q-icon
        v-else
        name="flag"
        size="14px"
        class="name-flag-placeholder"
      />
      <span class="name-text">{{ player.name || '-' }}</span>
    </div>
    <div
      v-if="player.personality || player.media_handling"
      class="name-meta"
    >
      {{ [player.personality, player.media_handling].filter(Boolean).join(' · ') }}
    </div>
  </div>

  <div v-else-if="column.name === 'nationality_display'"
       class="flex items-center no-wrap nationality-cell">
    <img v-if="player.nationalityIso"
         :src="`https://flagcdn.com/w40/${player.nationalityIso.toLowerCase()}.png`"
         :alt="player.nationality || 'Flag'"
         width="20"
         height="13"
         class="nationality-flag flex-shrink-0"
         @error="onFlagError($event, player)" />
    <q-icon v-else
            name="flag"
            size="xs"
            :color="isDark ? 'grey-6' : 'grey-7'"
            class="nationality-flag-placeholder flex-shrink-0" />
    <span class="nationality-text">{{ player.nationality || "-" }}</span>
  </div>

  <!-- Position cell: position text + best role subtitle -->
  <div v-else-if="column.name === 'position'" class="position-cell">
    <span class="position-text">{{ player.position || '-' }}</span>
    <span v-if="player.bestRoleOverall" class="position-role">{{ roleLabel(player.bestRoleOverall) }}</span>
  </div>

  <div v-else-if="column.name === 'club'" class="club-cell">
    <TeamLogo
      v-if="player[column.field] && player[column.field] !== '-'"
      :team-name="player[column.field]"
      :size="26"
      class="club-logo"
    />
    <div class="club-text">
      <span class="club-link"
            @click.stop="$emit('club-click', player)"
            :title="`View ${player[column.field]} team page`">
        {{ player[column.field] !== undefined && player[column.field] !== null
            ? player[column.field]
            : "-" }}
      </span>
      <span
        v-if="player.division"
        class="club-division"
        @click.stop="$emit('division-click', player.division)"
        :title="`View ${player.division} league page`"
      >{{ player.division }}</span>
    </div>
  </div>

  <span v-else-if="column.name === 'interest'" :class="['interest', player.interest]">{{ interestText(player.interest) || '–' }}</span>

  <span v-else-if="column.name === 'contract'" :title="player.contractEnd ? `Ends ${monthText(player.contractEnd)}` : null">{{ contractText(contractDaysOf(player)) }}</span>

  <span v-else-if="column.name === 'loanEnd'">{{ monthText(player.loanEnd) || '–' }}</span>

  <span v-else>
    {{ player[column.field] !== undefined && player[column.field] !== null
        ? player[column.field]
        : "-" }}
  </span>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed } from 'vue'
import { isEstimateText, WAGE_ESTIMATE_HINT } from '../../utils/currencyUtils'
import { describeInfCode, splitInfCodes, UNCONFIRMED_INF_CODES } from '../../utils/infFlags.js'
import { interestText } from '../../utils/interest'
import { formatStat } from '../../utils/performanceStats'
import { contractDaysOf, contractText, monthText } from '../../utils/playerFacts'
import { roleLabel } from '../../utils/playerRoles'
import TeamLogo from '../TeamLogo.vue'
import StatGauge from './StatGauge.vue'
import TrendSparkline from './TrendSparkline.vue'

export default {
  name: 'PlayerTableCell',
  components: { StatGauge, TeamLogo, TrendSparkline },
  props: {
    player: {
      type: Object,
      required: true,
    },
    column: {
      type: Object,
      required: true,
    },
    displayValue: {
      type: [String, Number, Object],
      default: undefined,
    },
    getUnifiedRatingClass: {
      type: Function,
      required: true,
    },
    getTotalStatsRatingClass: {
      type: Function,
      required: true,
    },
    getValueScoreClass: {
      type: Function,
      required: true,
    },
    getMoneyClass: {
      type: Function,
      required: true,
    },
    formatDisplayCurrency: {
      type: Function,
      required: true,
    },
    onFlagError: {
      type: Function,
      required: true,
    },
    columnMaxValues: {
      type: Object,
      default: () => ({}),
    },
  },
  emits: ['club-click', 'division-click'],
  setup() {
    const $q = useQuasar()
    const isDark = computed(() => $q.dark.isActive)
    return {
      isDark,
      isEstimateText,
      WAGE_ESTIMATE_HINT,
      splitInfCodes,
      describeInfCode,
      contractDaysOf,
      contractText,
      monthText,
      roleLabel,
      formatStat,
      interestText,
      unconfirmedInfCodes: UNCONFIRMED_INF_CODES,
    }
  },
}
</script>

<style lang="scss" scoped>
.inf-cell {
  display: flex;
  flex-wrap: wrap;
  gap: calc(3px * var(--table-scale, 1));
}

.inf-chip {
  font-size: calc(0.7rem * var(--table-scale, 1));
  font-weight: 600;
  line-height: 1;
  padding: calc(3px * var(--table-scale, 1)) calc(5px * var(--table-scale, 1));
  border-radius: 4px;
  border: 1px solid currentColor;
  opacity: 0.9;
}

.inf-chip--inj {
  color: #d9534f;
}

.inf-chip--loa {
  color: #3b82f6;
}

.inf-chip--wnt {
  color: #a16207;
}

@import './PlayerTableStyles.scss';

.modern-stat-badge {
  padding: calc(3px * var(--table-scale, 1)) calc(8px * var(--table-scale, 1));
  border-radius: 8px;
  font-size: calc(0.78rem * var(--table-scale, 1));
  font-weight: 700;
  text-align: center;
  min-width: calc(34px * var(--table-scale, 1));
  display: inline-block;
  border: 1px solid transparent;
  text-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.1);

  .body--dark & {
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
  }
}

.money-value {
  font-weight: 500;
}

.money-uniform {
  color: var(--text-primary);
}

.money-na {
  color: var(--text-muted);
}

/* Name cell */
.name-cell {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.name-primary {
  display: flex;
  align-items: center;
  gap: calc(6px * var(--table-scale, 1));
  min-width: 0;
}

.name-flag {
  flex-shrink: 0;
  width: calc(16px * var(--table-scale, 1)) !important;
  height: calc(11px * var(--table-scale, 1)) !important;
  border-radius: 2px;
  border: 1px solid rgba(0, 0, 0, 0.15);
  object-fit: cover;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);

  .body--dark & {
    border-color: rgba(255, 255, 255, 0.15);
  }
}

.name-flag-placeholder {
  flex-shrink: 0;
  width: calc(16px * var(--table-scale, 1));
  font-size: calc(14px * var(--table-scale, 1)) !important;
  color: var(--text-muted);
}

.name-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 600;
  min-width: 0;
}

.name-meta {
  font-size: calc(0.72rem * var(--table-scale, 1));
  color: var(--text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.2;
}

/* Legacy nationality cell (kept in case column is still used elsewhere) */
.nationality-flag {
  border: 1px solid rgba(0, 0, 0, 0.15);
  object-fit: cover;
  margin-right: calc(8px * var(--table-scale, 1));
  width: calc(20px * var(--table-scale, 1)) !important;
  height: calc(13px * var(--table-scale, 1)) !important;
  flex-shrink: 0;
  border-radius: 3px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);

  .body--dark & {
    border: 1px solid rgba(255, 255, 255, 0.15);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.3);
  }
}

.nationality-flag-placeholder {
  margin-right: calc(8px * var(--table-scale, 1));
  width: calc(20px * var(--table-scale, 1));
  height: calc(13px * var(--table-scale, 1));
  flex-shrink: 0;
  color: var(--text-muted);
}

.nationality-cell {
  width: 100%;
  overflow: hidden;

  .nationality-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
    min-width: 0;
    font-weight: 500;
  }
}

.club-cell {
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: calc(8px * var(--table-scale, 1));
  min-width: 0;
}

.club-logo {
  flex-shrink: 0;

  // Over the px sizes that TeamLogo sets on these elements.
  :deep(.team-logo),
  :deep(.team-logo-placeholder) {
    width: calc(26px * var(--table-scale, 1)) !important;
    height: calc(26px * var(--table-scale, 1)) !important;
  }

  :deep(.q-icon),
  :deep(.q-spinner) {
    font-size: calc(15.6px * var(--table-scale, 1)) !important;
  }
}

.club-text {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  overflow: hidden;
}

.club-cell .club-link {
  cursor: pointer;
  color: inherit;
  text-decoration: none;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.club-cell .club-link:hover {
  text-decoration: underline;
}

.body--dark .club-cell .club-link:hover {
  color: #81C784;
}

.body--light .club-cell .club-link:hover {
  color: #2E7D32;
}

/* Position cell */
.position-cell {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.position-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 600;
}

.position-role {
  font-size: calc(0.72rem * var(--table-scale, 1));
  color: var(--text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.2;
}

.club-division {
  font-size: calc(0.72rem * var(--table-scale, 1));
  color: var(--text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.2;
  cursor: pointer;

  &:hover {
    color: var(--accent);
    text-decoration: underline;
  }
}
</style>

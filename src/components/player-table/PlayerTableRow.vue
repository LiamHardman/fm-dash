<template>
  <q-tr :props="props"
        @click="$emit('row-click', props.row)"
        @keydown.enter="$emit('row-click', props.row)"
        @keydown.space.prevent="$emit('row-click', props.row)"
        @contextmenu="$emit('right-click', $event, props.row)"
        class="cursor-pointer table-row-hover modern-table-row"
        tabindex="0"
        role="button"
        :aria-label="`Open details for ${props.row.name || 'player'}`">
    <q-td v-for="col in columns"
          :key="col.name"
          :props="props"
          :class="[col.classes, 'table-cell-enhanced']"
          :style="col.style">
      <PlayerTableCell
        :player="props.row"
        :column="col"
        :display-value="getDisplayValue(props.row, col)"
        :get-unified-rating-class="getUnifiedRatingClass"
        :get-total-stats-rating-class="getTotalStatsRatingClass"
        :get-value-score-class="getValueScoreClass"
        :get-money-class="getMoneyClass"
        :format-display-currency="formatDisplayCurrency"
        :on-flag-error="onFlagError"
        :column-max-values="columnMaxValues"
        @club-click="$emit('club-click', $event)"
        @division-click="$emit('division-click', $event)"
      />
    </q-td>
  </q-tr>
</template>

<script>
import PlayerTableCell from './PlayerTableCell.vue'

export default {
  name: 'PlayerTableRow',
  components: {
    PlayerTableCell,
  },
  props: {
    props: {
      type: Object,
      required: true,
    },
    // Not props.cols: QTable copies those on every render, which would re-render every cell.
    columns: {
      type: Array,
      required: true,
    },
    getDisplayValue: {
      type: Function,
      required: true,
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
  emits: ['row-click', 'right-click', 'club-click', 'division-click'],
}
</script>

<style lang="scss" scoped>
@import './PlayerTableStyles.scss';
.modern-table-row {
  transition: all 0.2s ease;
  
  &:hover {
    background: rgba(46, 116, 181, 0.04) !important;
    box-shadow: 0 2px 8px rgba(46, 116, 181, 0.15);
    transform: translateY(-1px);
    
    .body--dark & {
      background: rgba(255, 255, 255, 0.04) !important;
      box-shadow: 0 2px 8px rgba(255, 255, 255, 0.15);
    }
  }
  
  &:nth-child(even) {
    background: rgba(46, 116, 181, 0.02);
    
    .body--dark & {
      background: rgba(255, 255, 255, 0.02);
    }
    
    &:hover {
      background: rgba(46, 116, 181, 0.06) !important;
      
      .body--dark & {
        background: rgba(255, 255, 255, 0.06) !important;
      }
    }
  }
}

.modern-table-row:focus-visible {
  outline: 3px solid var(--q-primary);
  outline-offset: -3px;
}

@media (max-width: 600px) {
  .modern-table-row :deep(.q-td) { font-size: 0.78rem; }
}

.table-cell-enhanced.filtered-stat {
  background: var(--accent-soft);
}

.table-cell-enhanced {
  color: var(--text-primary) !important;
  font-weight: 500;
  height: calc((var(--density-row-height) + 4px) * var(--table-scale, 1)) !important;
  padding: 1px calc(6px * var(--table-scale, 1)) !important;
  font-size: calc(var(--density-font-size) * var(--table-scale, 1));

  .body--dark & {
    color: rgba(255, 255, 255, 0.85) !important;
  }
}
</style>

<script setup lang="ts" generic="T">
import { computed, ref } from 'vue'
import { clippedTitle } from '../composables/tooltip'
import { nextIndex } from '../composables/tableNav'

export interface Column<R> {
  key: string
  label: string
  // Sort value; also the default cell text when no #cell-<key> slot is given.
  value: (row: R) => string | number
  align?: 'right'
}

const props = defineProps<{
  rows: T[]
  columns: Column<T>[]
  rowKey: (row: T) => string
  isActive?: (row: T) => boolean
  caption: string
  defaultSort?: { key: string; dir: 'asc' | 'desc' }
}>()
const emit = defineEmits<{ select: [row: T] }>()

const sort = ref<{ key: string; dir: 'asc' | 'desc' } | null>(props.defaultSort ?? null)

function toggleSort(key: string) {
  const s = activeSort.value
  sort.value = s && s.key === key ? { key, dir: s.dir === 'asc' ? 'desc' : 'asc' } : { key, dir: 'asc' }
}

// The sort in force. A column can disappear (App.vue hides some while the detail
// panel is docked); the rows then use the default sort instead of silently going
// unsorted, and the chosen sort comes back with its column.
const activeSort = computed(() => {
  const present = (k: string) => props.columns.some((c) => c.key === k)
  const s = sort.value
  if (s && present(s.key)) return s
  const d = props.defaultSort
  return d && present(d.key) ? d : null
})

const sorted = computed(() => {
  const s = activeSort.value
  const col = s && props.columns.find((c) => c.key === s.key)
  if (!s || !col) return props.rows
  const sign = s.dir === 'asc' ? 1 : -1
  return [...props.rows].sort((a, b) => {
    const x = col.value(a)
    const y = col.value(b)
    const cmp =
      typeof x === 'number' && typeof y === 'number'
        ? x - y
        : String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' })
    return cmp * sign
  })
})

// Set on hover, when the cell's real width is known.
function showFullText(e: MouseEvent) {
  const el = e.currentTarget as HTMLElement
  const full = clippedTitle(el)
  if (full) el.title = full
  else el.removeAttribute('title')
}

// Keyboard: one row is the Tab stop (the focused one, else the open one, else
// the first) and the arrow keys move between rows; Left/Right move between the
// sortable headers and Down goes from a header into the rows.
const root = ref<HTMLElement | null>(null)
const focusedKey = ref<string | null>(null)
const tabStopKey = computed(() => {
  const keys = sorted.value.map(props.rowKey)
  if (focusedKey.value !== null && keys.includes(focusedKey.value)) return focusedKey.value
  const open = sorted.value.find((r) => props.isActive?.(r))
  return open ? props.rowKey(open) : (keys[0] ?? null)
})

const items = (selector: string) => Array.from(root.value?.querySelectorAll<HTMLElement>(selector) ?? [])

function onRowKeydown(e: KeyboardEvent) {
  const rows = items('.lt__open')
  const i = rows.indexOf(e.target as HTMLElement)
  if (i < 0) return
  if (e.key === 'ArrowUp' && i === 0) {
    e.preventDefault()
    items('.lt__sort')[0]?.focus()
    return
  }
  const n = nextIndex(e.key, i, rows.length, 'vertical')
  if (n === null) return
  e.preventDefault()
  rows[n]?.focus()
  // With the detail panel open on a row of this table, the panel follows the
  // arrows. Landing on the row already shown must not re-select it (that closes it).
  const row = sorted.value[n]
  if (n !== i && row !== undefined && sorted.value.some((r) => props.isActive?.(r)) && !props.isActive?.(row)) {
    emit('select', row)
  }
}

function onHeadKeydown(e: KeyboardEvent) {
  const heads = items('.lt__sort')
  const i = heads.indexOf(e.target as HTMLElement)
  if (i < 0) return
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    const rows = items('.lt__open')
    ;(rows.find((r) => r.tabIndex === 0) ?? rows[0])?.focus()
    return
  }
  const n = nextIndex(e.key, i, heads.length, 'horizontal')
  if (n === null) return
  e.preventDefault()
  heads[n]?.focus()
}

// A click on the row (not on its button) takes focus too, so the arrow keys
// work right after clicking and the panel then follows them.
function onButtonClick(e: MouseEvent, row: T) {
  ;(e.currentTarget as HTMLElement).focus({ preventScroll: true })
  emit('select', row)
}

function onRowClick(e: MouseEvent, row: T) {
  ;(e.currentTarget as HTMLElement).querySelector<HTMLElement>('.lt__open')?.focus({ preventScroll: true })
  emit('select', row)
}

const ariaSort = (key: string) =>
  activeSort.value?.key === key ? (activeSort.value.dir === 'asc' ? 'ascending' : 'descending') : 'none'
</script>

<template>
  <div ref="root" class="lt">
    <table>
      <caption class="sr-only">{{ caption }}</caption>
      <thead @keydown="onHeadKeydown">
        <tr>
          <th v-for="col in columns" :key="col.key" scope="col" :aria-sort="ariaSort(col.key)" :class="{ 'lt__num': col.align === 'right' }">
            <button type="button" class="lt__sort" @click="toggleSort(col.key)">
              {{ col.label }}
              <span class="lt__arrow" aria-hidden="true">{{ activeSort?.key === col.key ? (activeSort.dir === 'asc' ? '▲' : '▼') : '' }}</span>
            </button>
          </th>
        </tr>
      </thead>
      <tbody @keydown="onRowKeydown">
        <tr
          v-for="row in sorted"
          :key="rowKey(row)"
          class="lt__row"
          :class="{ 'lt__row--open': isActive?.(row) }"
          @click="onRowClick($event, row)"
        >
          <td v-for="(col, i) in columns" :key="col.key" :class="{ 'lt__num': col.align === 'right' }" @mouseenter="showFullText">
            <button
              v-if="i === 0"
              type="button"
              class="lt__open"
              :tabindex="rowKey(row) === tabStopKey ? 0 : -1"
              :aria-expanded="!!isActive?.(row)"
              @focus="focusedKey = rowKey(row)"
              @click.stop="onButtonClick($event, row)"
            >
              <slot :name="`cell-${col.key}`" :row="row">{{ col.value(row) }}</slot>
            </button>
            <slot v-else :name="`cell-${col.key}`" :row="row">{{ col.value(row) }}</slot>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.lt {
  background: var(--card-bg);
  border: 1px solid var(--border);
  border-radius: 10px;
  overflow-x: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.85rem;
}
thead th {
  text-align: left;
  font-weight: 600;
  color: var(--text-dim);
  font-size: 0.8rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
  padding: 0;
}
.lt__sort {
  all: unset;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.55rem 0.75rem;
  cursor: pointer;
  width: 100%;
}
.lt__sort:hover {
  color: var(--text);
}
.lt__sort:focus-visible,
.lt__open:focus-visible {
  outline: 2px solid var(--ok-t);
  outline-offset: -2px;
}
.lt__arrow {
  font-size: 0.65rem;
  min-width: 0.7em;
}
tbody td {
  padding: 0.4rem 0.75rem;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
  max-width: 28ch;
  overflow: hidden;
  text-overflow: ellipsis;
}
tbody tr:last-child td {
  border-bottom: 0;
}
.lt__row {
  cursor: pointer;
}
.lt__row:hover {
  background: rgb(var(--tint-rgb) / 0.03);
}
.lt__row--open {
  /* kept subtle: status badges on it must stay >= 4.5:1 */
  background: rgb(var(--tint-rgb) / 0.04);
  box-shadow: inset 3px 0 0 var(--text-dim); /* neutral, not the section's type colour */
}
.lt__num {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
thead .lt__num .lt__sort {
  justify-content: flex-end;
}
.lt__open {
  all: unset;
  box-sizing: border-box;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: 600;
  color: var(--text);
  max-width: 100%;
}
</style>

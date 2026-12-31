<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Who changed something on which day, as far back as fits, at most a year.
import { dayName, formatDay, t, tn } from '@keymaster/shared'
import { computed, onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { type Days, lastWeeks, shade } from './clients'

const props = defineProps<{
  /** The clients to count, by name. */
  clients: { name: string; days: Days }[]
  today: Date
  /** Where a day leads, if it does. */
  link?: (day: string) => string | undefined
}>()

const box = useTemplateRef('box')
const width = ref(0)
const observer = new ResizeObserver(([entry]) => (width.value = entry?.contentRect.width ?? 0))
onMounted(() => box.value && observer.observe(box.value))
onUnmounted(() => observer.disconnect())

const count = computed(() => Math.min(53, Math.max(1, Math.floor((width.value - 50) / 15))))
const weeks = computed(() =>
  lastWeeks(props.today, count.value).map((week) =>
    week.map((date) => {
      const name = dayName(date)
      const each = props.clients.flatMap((c) => (c.days.get(name) ? [{ name: c.name, count: c.days.get(name) ?? 0 }] : []))
      const sum = each.reduce((n, c) => n + c.count, 0)
      const what = !sum ? t('admin.changes_none') : props.clients.length === 1 ? tn('admin.changes', sum) : each.map((c) => `${c.name} ${c.count}`).join(', ')
      return { name, sum, title: `${formatDay(date)}: ${what}`, to: props.link?.(name) }
    }),
  ),
)
const total = computed(() => weeks.value.flat().reduce((n, day) => n + day.sum, 0))

// a month is named above its first whole week, unless the next one is too close
const months = computed(() => {
  const mondays = lastWeeks(props.today, count.value).flatMap((week) => (week[0] ? [week[0]] : []))
  return mondays.flatMap((day, i) => {
    const starts = i === 0 ? day.getDate() < 9 : day.getMonth() !== mondays[i - 1]?.getMonth()
    return starts && i < mondays.length - 2 ? [{ column: i + 1, name: formatDay(day, { month: 'short' }) }] : []
  })
})
const weekdays = computed(() => (lastWeeks(props.today, 2)[0] ?? []).flatMap((day, i) => (i % 2 === 0 && i < 5 ? [{ row: i + 1, name: formatDay(day, { weekday: 'short' }) }] : [])))
</script>

<template>
  <div ref="box">
    <header>
      <div>
        <h2>{{ tn('admin.changes', total) }}</h2>
        <p>
          {{ clients.length === 1 && clients[0] ? t('admin.changes_by', clients[0].name) : t('admin.changes_by_all') }},
          {{ count < 53 ? t('admin.last_weeks', count) : t('admin.last_year') }}
        </p>
      </div>
      <slot />
    </header>
    <!-- the days are shortcuts for the mouse; the page has a button for the same -->
    <div class="chart" aria-hidden="true">
      <div class="weekdays">
        <span v-for="d in weekdays" :key="d.row" :style="{ gridRow: d.row }">{{ d.name }}</span>
      </div>
      <div class="months" :style="{ gridTemplateColumns: `repeat(${count}, minmax(0, 1fr))` }">
        <span v-for="m in months" :key="m.column" :style="{ gridColumn: m.column }">{{ m.name }}</span>
      </div>
      <div class="days" :style="{ gridTemplateColumns: `repeat(${count}, minmax(0, 1fr))` }">
        <template v-for="week in weeks">
          <component :is="d.to ? 'RouterLink' : 'i'" v-for="d in week" :key="d.name" :to="d.to" :tabindex="d.to ? -1 : undefined" :title="d.title" :class="`shade${shade(d.sum)}`" />
        </template>
      </div>
    </div>
    <footer>
      <span>{{ t(link ? 'admin.chart_undo' : 'admin.chart_open') }}</span>
      <span class="legend">{{ t('admin.less') }} <i v-for="n in 5" :key="n" :class="`shade${n - 1}`"></i> {{ t('admin.more') }}</span>
    </footer>
  </div>
</template>

<style scoped>
header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 16px 12px;
}
header p {
  font-size: 13px;
}
.chart {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr);
  gap: 4px;
  padding: 0 16px;
  color: var(--muted);
  font-size: 12.5px;
}
.weekdays {
  display: grid;
  grid-row: 2;
  grid-template-rows: repeat(7, minmax(0, 1fr));
  gap: 3px;
  align-items: center;
  line-height: 1;
}
.months,
.days {
  display: grid;
  grid-column: 2;
  gap: 3px;
}
.months {
  height: 18px;
}
.months span {
  width: 0;
  white-space: nowrap;
}
.days {
  grid-template-rows: repeat(7, auto);
  grid-auto-flow: column;
}
.days > * {
  min-width: 0;
  aspect-ratio: 1;
  border-radius: 3px;
}
.days a:hover {
  outline: 2px solid var(--text);
}
footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 6px;
  padding: 12px 16px 14px;
  color: var(--muted);
  font-size: 13px;
}
.legend i {
  display: inline-block;
  width: 12px;
  height: 12px;
  margin: 0 1px;
  border-radius: 3px;
  vertical-align: -2px;
}
</style>

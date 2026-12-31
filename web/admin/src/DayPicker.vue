<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The days that can still be undone, large enough to pick one.
import { dayName, dayOf, formatDay, t, tn } from '@keymaster/shared'
import { computed, nextTick, onMounted, useTemplateRef } from 'vue'
import { type Days, daysAgo, lastWeeks, shade } from './clients'

const props = defineProps<{ days: Days; first: string; today: Date; disabled?: boolean }>()
/** The name of the picked day. */
const day = defineModel<string>()

const weeks = computed(() => {
  const span = Math.max(0, (props.today.getTime() - (dayOf(props.first) ?? props.today).getTime()) / 86_400_000)
  return lastWeeks(props.today, Math.ceil((span + 7) / 7) + 1)
    .map((week) => week.map((date) => ({ date, name: dayName(date), count: props.days.get(dayName(date)) ?? 0 })))
    .filter((week) => week.some((d) => d.name >= props.first))
})
const weekdays = computed(() => (lastWeeks(props.today, 2)[0] ?? []).map((d) => formatDay(d, { weekday: 'short' })))
const title = (d: { date: Date; count: number }) => `${formatDay(d.date)}: ${d.count ? tn('admin.changes', d.count) : t('admin.changes_none')}`

// one stop for Tab, then the arrow keys
const grid = useTemplateRef('grid')
const stop = computed(() => day.value ?? dayName(props.today))
const steps: Record<string, number> = { ArrowLeft: 7, ArrowRight: -7, ArrowUp: 1, ArrowDown: -1 }
async function move(event: KeyboardEvent, from: Date) {
  const step = steps[event.key]
  if (!step) return
  event.preventDefault()
  await nextTick()
  grid.value?.querySelector<HTMLElement>(`[data-day="${dayName(daysAgo(from, step))}"]`)?.focus()
}
// the newest are at the end, if there are too many for the page
onMounted(() => grid.value?.scrollTo({ left: grid.value.scrollWidth }))
</script>

<template>
  <div ref="grid" class="grid" role="group" :aria-label="t('admin.undo_which')">
    <span v-for="name in weekdays" :key="name" aria-hidden="true">{{ name }}</span>
    <template v-for="week in weeks">
      <template v-for="(d, i) in week" :key="d.name">
        <button
          v-if="d.name >= first"
          type="button"
          :class="[`shade${shade(d.count)}`, { since: day && d.name >= day }]"
          :style="{ gridRow: i + 1 }"
          :data-day="d.name"
          :title="title(d)"
          :aria-label="title(d)"
          :aria-pressed="d.name === day"
          :tabindex="d.name === stop ? 0 : -1"
          :disabled="disabled"
          @click="day = d.name"
          @keydown="move($event, d.date)"
        >
          {{ d.date.getDate() }}
        </button>
        <i v-else></i>
      </template>
    </template>
  </div>
</template>

<style scoped>
.grid {
  display: grid;
  grid-template-rows: repeat(7, 34px);
  grid-auto-flow: column;
  grid-auto-columns: 34px;
  gap: 4px;
  padding: 3px;
  overflow-x: auto;
}
span {
  align-self: center;
  color: var(--muted);
  font-size: 12.5px;
}
button {
  height: 34px;
  min-height: 0;
  padding: 0;
  border: 0;
  border-radius: 7px;
  font-size: 13px;
}
button:hover:enabled {
  outline: 2px solid var(--text);
}
.shade0 {
  color: var(--muted);
}
.shade1,
.shade2 {
  color: light-dark(#18202c, #fff);
}
.shade3,
.shade4 {
  color: light-dark(#fff, #17191d);
}
.since {
  outline: 2px solid var(--warn);
  outline-offset: -1px;
}
button:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
</style>

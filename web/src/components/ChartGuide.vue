<template>
  <div class="chart-guide">
    <div class="chart-guide__head" role="button" :aria-expanded="open" @click="open = !open">
      <span class="chart-guide__badge">?</span>
      <span class="chart-guide__title">{{ title }}</span>
      <span class="chart-guide__hint">点击{{ open ? '收起' : '展开' }}</span>
    </div>
    <div v-show="open" class="chart-guide__body">
      <p v-if="lead" class="chart-guide__lead">{{ lead }}</p>
      <ul class="chart-guide__list">
        <li v-for="(it, i) in items" :key="i" class="chart-guide__item">
          <span
            v-if="it.swatch"
            class="chart-guide__swatch"
            :class="[`swatch--${it.swatch.tone || 'accent'}`, `swatch--${it.swatch.shape || 'bar'}`]"
          />
          <span class="chart-guide__term">{{ it.term }}</span>
          <span class="chart-guide__desc">{{ it.desc }}</span>
        </li>
      </ul>
      <p v-if="note" class="chart-guide__note">{{ note }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'

export interface GuideSwatch {
  shape?: 'bar' | 'line' | 'dash' | 'dot'
  tone?: 'hot' | 'warm' | 'cold' | 'accent' | 'blue' | 'green' | 'neutral' | 'text'
}
export interface GuideItem {
  term: string
  desc: string
  swatch?: GuideSwatch
}

const props = withDefaults(
  defineProps<{
    title?: string
    lead?: string
    items: GuideItem[]
    note?: string
    defaultOpen?: boolean
  }>(),
  { title: '怎么读这张图', lead: '', note: '', defaultOpen: true }
)
const open = ref(props.defaultOpen)
</script>

<style scoped>
.chart-guide {
  border: 1px solid var(--color-border);
  border-left: 3px solid var(--color-accent);
  border-radius: var(--radius-sm);
  background: var(--color-surface-2);
  margin: 0 0 12px;
  font-size: var(--fs-sm);
}
.chart-guide__head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  cursor: pointer;
  user-select: none;
}
.chart-guide__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 1px solid var(--color-accent);
  color: var(--color-accent);
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
}
.chart-guide__title { font-weight: 600; color: var(--color-text); }
.chart-guide__hint { margin-left: auto; font-size: var(--fs-xs); color: var(--color-muted); }
.chart-guide__body { padding: 0 12px 10px 12px; }
.chart-guide__lead { margin: 0 0 8px; color: var(--color-text); line-height: 1.65; }
.chart-guide__list { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
.chart-guide__item { display: flex; align-items: baseline; gap: 8px; line-height: 1.6; }
.chart-guide__term { font-weight: 600; color: var(--color-text); white-space: nowrap; }
.chart-guide__desc { color: var(--color-muted); }
.chart-guide__swatch { display: inline-block; flex-shrink: 0; transform: translateY(-2px); }
.swatch--bar { width: 12px; height: 10px; border-radius: 2px; }
.swatch--line { width: 14px; height: 2px; border-radius: 1px; }
.swatch--dash { width: 14px; height: 0; border-top: 2px dashed currentColor; }
.swatch--dot { width: 9px; height: 9px; border-radius: 50%; }
.swatch--hot { background: var(--color-danger); color: var(--color-danger); }
.swatch--warm { background: var(--color-accent); color: var(--color-accent); }
.swatch--cold { background: var(--color-muted); color: var(--color-muted); }
.swatch--accent { background: var(--color-accent); color: var(--color-accent); }
.swatch--blue { background: var(--color-cool); color: var(--color-cool); }
.swatch--green { background: var(--color-good); color: var(--color-good); }
.swatch--neutral { background: var(--color-muted); color: var(--color-muted); }
.swatch--text { background: var(--color-text); color: var(--color-text); }
.chart-guide__note {
  margin: 8px 0 0;
  padding-top: 8px;
  border-top: 1px dashed var(--color-border);
  color: var(--color-muted);
  line-height: 1.6;
}
</style>

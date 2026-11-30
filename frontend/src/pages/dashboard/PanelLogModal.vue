<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, saveFile } from '../../api'
import { XButton, XCheckbox, XEmpty, XMenu, XModal, XStatusDot, type MenuItem } from '../../kit'
import { clockOf } from '../../i18n/zone'
import { atTop, useAutoRefresh } from './autoRefresh'

/** The panel's own log, or the space-ui unit's journal with SysLog on. */
const open = defineModel<boolean>('open', { default: false })
const { t, locale } = useI18n()

const counts = [10, 20, 50, 100, 500]
// Values are the syslog priorities; the panel's own log understands them too.
const levels = [
  { value: 'debug', label: 'Debug', tone: 'debug', dot: 'var(--upload)' },
  { value: 'info', label: 'Info', tone: 'info', dot: 'var(--acc)' },
  { value: 'notice', label: 'Notice', tone: 'info', dot: 'var(--acc)' },
  { value: 'warning', label: 'Warning', tone: 'warn', dot: 'var(--warn)' },
  { value: 'err', label: 'Error', tone: 'err', dot: 'var(--err)' },
]
const tones: Record<string, string> = { DEBUG: 'debug', INFO: 'info', NOTICE: 'info', WARNING: 'warn', ERROR: 'err', CRITICAL: 'err' }

const count = ref(100)
const level = ref('info')
const syslog = ref(false)
const lines = ref<string[]>([])
const loading = ref(false)
const failed = ref('')

const current = computed(() => levels.find((l) => l.value === level.value) ?? levels[1]!)
const countItems = computed<MenuItem[]>(() => counts.map((n) => ({ key: String(n), label: String(n), checked: n === count.value })))
const levelItems = computed<MenuItem[]>(() => levels.map((l) => ({ key: l.value, label: l.label, dot: l.dot, checked: l.value === level.value })))

// Panel lines read "2026/09/18 04:13:30 INFO - XRAY: message"; journal lines are shown as they are.
const LINE = /^(\d{4})\/(\d{2})\/(\d{2}) (\d{2}:\d{2}:\d{2}) ([A-Z]+) - (.*)$/

interface Row {
  time?: string
  lvl?: string
  tone?: string
  src?: string
  msg?: string
  raw?: string
}
interface Day {
  /** "2026/09/18", or empty before the first dated line. */
  date: string
  label: string
  rows: Row[]
}

/**
 * The server's date as the panel's language says it: «18 сентября», with the
 * year when it is not this one by the panel's clock.
 */
function dayLabel(year: number, month: number, day: number) {
  const thisYear = year === clockOf(Date.now()).year
  return new Intl.DateTimeFormat(locale.value, { day: 'numeric', month: 'long', year: thisYear ? undefined : 'numeric', timeZone: 'UTC' }).format(
    Date.UTC(year, month - 1, day),
  )
}

/** The lines under their days, a day as long as its lines run; a line without a date stays with the one above it. */
const days = computed(() => {
  const out: Day[] = []
  for (const raw of lines.value) {
    const m = LINE.exec(raw)
    let row: Row = { raw }
    if (m) {
      const [, y, mo, d, time, lvl, rest] = m as unknown as [string, string, string, string, string, string, string]
      const date = `${y}/${mo}/${d}`
      if (date !== out.at(-1)?.date) out.push({ date, label: dayLabel(Number(y), Number(mo), Number(d)), rows: [] })
      const xray = rest.startsWith('XRAY:')
      row = { time, lvl, tone: tones[lvl] ?? 'plain', src: xray ? 'XRAY:' : 'PANEL:', msg: xray ? rest.slice(5).trimStart() : rest }
    }
    if (!out.length) out.push({ date: '', label: '', rows: [] })
    out.at(-1)!.rows.push(row)
  }
  return out
})

let request = 0
/** quiet: the five-second refresh, which keeps the lines in view on screen and says nothing of a failure. */
async function load(quiet = false) {
  const id = ++request
  if (!quiet) {
    loading.value = true
    failed.value = ''
  }
  const body = new FormData()
  body.set('level', level.value)
  body.set('syslog', String(syslog.value))
  try {
    const reply = await api.post<string[] | null>(`panel/api/server/logs/${count.value}`, body)
    if (id === request) {
      lines.value = (reply ?? []).filter((l) => l.trim())
      failed.value = ''
    }
  } catch (e) {
    if (id !== request || quiet) return
    lines.value = []
    failed.value = e instanceof ApiError ? e.message : String(e)
  } finally {
    if (id === request) loading.value = false
  }
}

watch(open, (on) => on && load(), { immediate: true })
watch([count, level, syslog], () => open.value && load())

// The newest lines come in every five seconds, unless the reader has scrolled down to older ones.
const scroller = ref<HTMLElement | null>(null)
useAutoRefresh(open, () => load(true), () => loading.value || !atTop(scroller.value))

function download() {
  saveFile(lines.value.join('\n'), 'space-ui.log')
}

// Skeleton bars: message widths vary like real lines.
const skeleton = [62, 48, 71, 55, 38, 66, 52, 44, 69, 58, 41, 63]
</script>

<template>
  <XModal v-model:open="open" :title="t('dashboard.panelLog')" size="wide" flush full>
    <template #subtitle>
      {{ t('dashboard.logLines', { n: count }) }} · <span class="mono">journalctl -u space-ui</span>
    </template>

    <div class="log-bar">
      <XMenu v-slot="{ props }" :items="countItems" :title="t('dashboard.logRows')" placement="bottom-start" sheet @select="count = Number($event)">
        <XButton v-bind="props" :label="`${t('dashboard.logRows')}: ${count}`" caret class="log-rows">
          <span class="x-caps log-filter__label">{{ t('dashboard.logRows') }}</span> <span class="mono">{{ count }}</span>
        </XButton>
      </XMenu>

      <XMenu v-slot="{ props }" :items="levelItems" :title="t('dashboard.logLevel')" placement="bottom-start" sheet @select="level = $event">
        <XButton v-bind="props" :label="`${t('dashboard.logLevel')}: ${current.label}`" caret class="log-level">
          <span class="x-caps log-filter__label">{{ t('dashboard.logLevel') }}</span> <XStatusDot size="sm" :color="current.dot" class="log-filter__dot" /> {{ current.label }}
        </XButton>
      </XMenu>

      <XCheckbox v-model="syslog" boxed class="log-syslog">SysLog</XCheckbox>

      <XButton icon="download" :label="t('dashboard.logDownload')" phone-icon-only class="log-download" @click="download">
        {{ t('dashboard.logDownload') }}
      </XButton>

      <XButton icon="refresh" :label="t('dashboard.logRefresh')" :loading="loading" class="log-refresh" @click="load()" />
    </div>

    <div class="log-area">
      <div class="log-box">
        <div ref="scroller" class="log-scroll" tabindex="0" :aria-busy="loading || undefined">
          <div v-if="loading" class="x-skeleton log-skeleton" aria-hidden="true">
            <div v-for="w in skeleton" :key="w" class="log-skeleton__row">
              <span class="x-skeleton__bar" style="width: 20%; max-width: 60px" />
              <span class="x-skeleton__bar" :style="{ width: `${w}%` }" />
            </div>
          </div>
          <XEmpty
            v-else-if="!lines.length"
            :title="failed ? t('dashboard.logFailed', { error: failed }) : t('dashboard.logEmpty')"
            :hint="failed ? undefined : t('dashboard.logEmptyHint')"
          />
          <template v-else>
            <template v-for="(day, d) in days" :key="d">
              <!-- The day is text too: a copied stretch of the log keeps it above its lines. -->
              <div v-if="day.label" class="log-day x-caps">{{ day.label }}</div>
              <div v-for="(row, i) in day.rows" :key="i" class="log-line">
                <!-- One line, so copied text keeps the spaces between the fields. -->
                <template v-if="row.time">
                  <span class="log-time">{{ row.time }}</span> <span :class="['log-lvl', `log-tone--${row.tone}`]">{{ row.lvl }}</span> <span class="log-src">{{ row.src }}</span> <span class="log-msg">{{ row.msg }}</span>
                </template>
                <span v-else class="log-msg">{{ row.raw }}</span>
              </div>
            </template>
          </template>
        </div>
      </div>
    </div>
  </XModal>
</template>

<style scoped>
.log-bar {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border-bottom: 1px solid var(--div);
  background: var(--foot);
}

.log-filter__label {
  margin-right: 2px;
}

/* Sits in the button's text line. */
.log-filter__dot {
  margin: 0 2px;
  vertical-align: middle;
}

.log-download {
  margin-left: auto;
}

.log-area {
  display: flex;
  flex: 1;
  min-height: 0;
  padding: 12px;
  background: var(--bg);
}

.log-box {
  display: flex;
  flex: 1;
  min-width: 0;
  /* The window as tall as the connection log's, 629px: it fits a 730px laptop window. */
  height: 482px;
  padding: 4px 2px 4px 0;
  border: 1px solid var(--line);
  border-radius: var(--nest-r);
  background: var(--bg);
  clip-path: inset(0 round var(--nest-r));
}

.log-scroll {
  flex: 1;
  min-width: 0;
  padding: 6px 10px 6px 12px;
  overflow: auto;
  outline: none;
  font: 400 var(--fs-12) / var(--lh-code) var(--font-mono);
}

/*
 * A line runs on under its message with the time standing out at the left:
 * a hanging indent of the time's box and the space after it. The box is room
 * for six digits and two colons, as the text font has its digits of one width
 * but narrower colons. The space stays a space between the two, as copied
 * text keeps only such a one, and is taken as .3em: a font's own differs by
 * well under a pixel. Long words, such as paths, break anywhere rather than
 * run past the box.
 */
.log-line {
  --log-time-w: calc(6ch + .6em);
  --log-indent: calc(var(--log-time-w) + .3em);
  margin-bottom: 2px;
  padding-left: var(--log-indent);
  text-indent: calc(-1 * var(--log-indent));
  overflow-wrap: anywhere;
}

.log-line > .log-time {
  display: inline-block;
  width: var(--log-time-w);
  text-indent: 0;
}

/* The day over its lines, with a rule to the right edge. */
.log-day {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 0 6px;
}

.log-day:first-child {
  margin-top: 2px;
}

.log-day::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--div);
}

.log-time { color: var(--upload); }
.log-lvl { font-weight: 500; color: var(--tone); }
.log-src { font-weight: 600; color: var(--fg2); }
.log-msg { color: var(--mut); }

.log-tone--debug { --tone: var(--upload); }
.log-tone--info { --tone: var(--acc); }
.log-tone--warn { --tone: var(--warn); }
.log-tone--err { --tone: var(--err); }
.log-tone--plain { --tone: var(--mut); }

/* On light backgrounds the solid tones are too pale for text. */
:root[data-theme='light'] .log-lvl.log-tone--warn { --tone: var(--warn-t); }
:root[data-theme='light'] .log-lvl.log-tone--err { --tone: var(--err-t); }

.log-skeleton {
  display: flex;
  flex-direction: column;
}

.log-skeleton__row {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 20px;
}

@media (max-width: 767px) {
  /*
   * The tools take two even lines, as in the Xray log: rows and SysLog
   * halving the first, the level across the second with the download and
   * refresh squares at its right.
   */
  .log-bar {
    flex-wrap: wrap;
    gap: 8px;
    padding: 10px 14px;
  }

  .log-bar > * {
    flex: none;
  }

  .log-bar > .log-rows,
  .log-bar > .log-syslog {
    flex: 1 1 calc(50% - 4px);
    min-width: 0;
  }

  .log-bar > .log-syslog {
    order: 1;
  }

  .log-bar > .log-level {
    flex: 1;
    min-width: 0;
    order: 2;
  }

  .log-bar > .log-download,
  .log-bar > .log-refresh {
    order: 3;
  }

  .log-box {
    height: auto;
  }
}
</style>

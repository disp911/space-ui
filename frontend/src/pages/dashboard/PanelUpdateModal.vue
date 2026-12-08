<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError } from '../../api'
import { toast, XButton, XChip, XInfoRow, XModal, XNotice, XStatusDot } from '../../kit'

export interface PanelUpdateInfo {
  currentVersion: string
  latestVersion: string
  updateAvailable: boolean
}

/** What update.sh recorded about the last update: "ok" or "failed" with the reason, empty while it runs. */
interface UpdateState {
  version: string
  result: '' | 'ok' | 'failed'
  detail: string
}

/** The current and the latest panel version; updating runs the updater and waits for its outcome. */
const open = defineModel<boolean>('open', { default: false })
const current = defineModel<PanelUpdateInfo>('info', { required: true })
const { t } = useI18n()

const updating = ref(false)
const failure = ref<{ version: string; reason: string } | null>(null)
const timedOut = ref(false)

// Asked again on opening, so a version installed meanwhile shows as up to date, here and on the dashboard.
watch(open, async (on) => {
  if (!on) return
  if (!updating.value) {
    failure.value = null
    timedOut.value = false
  }
  try {
    current.value = await api.get<PanelUpdateInfo>('panel/api/server/getPanelUpdateInfo')
  } catch {
    // keep what the dashboard already knows
  }
})

const POLL_MS = 3000
const WAIT_MS = 5 * 60 * 1000
let timer: ReturnType<typeof setTimeout> | undefined
onBeforeUnmount(() => clearTimeout(timer))

// The panel goes away while the updater swaps it, so failed requests only mean "not back yet".
function poll(deadline: number) {
  timer = setTimeout(async () => {
    try {
      const state = await api.get<UpdateState>('panel/api/server/updateState')
      if (state.result === 'ok') {
        location.reload()
        return
      }
      if (state.result === 'failed') {
        failure.value = { version: state.version, reason: state.detail }
        updating.value = false
        return
      }
    } catch {
      // restarting
    }
    if (Date.now() >= deadline) {
      timedOut.value = true
      updating.value = false
      return
    }
    poll(deadline)
  }, POLL_MS)
}

async function update() {
  failure.value = null
  timedOut.value = false
  updating.value = true
  try {
    await api.post('panel/api/server/updatePanel')
    poll(Date.now() + WAIT_MS)
  } catch (e) {
    toast('err', t('dashboard.actionFailed', { error: e instanceof ApiError ? e.message : String(e) }))
    updating.value = false
  }
}
</script>

<template>
  <XModal v-model:open="open" :title="t('dashboard.panelUpdate')" size="sm" :dismissible="!updating">
    <XNotice v-if="updating" tone="info">{{ t('dashboard.panelUpdateRunning') }}</XNotice>
    <XNotice v-else-if="failure" tone="err" :title="t('dashboard.panelUpdateFailed')">
      {{ t('dashboard.panelUpdateFailedText', failure) }}
    </XNotice>
    <XNotice v-else-if="timedOut" tone="warn" :title="t('dashboard.panelUpdateTimeout')">
      {{ t('dashboard.panelUpdateTimeoutText') }}
    </XNotice>
    <XNotice v-else-if="current.updateAvailable" tone="warn">{{ t('dashboard.panelUpdateText') }}</XNotice>

    <div class="panel-update__rows">
      <XInfoRow :label="t('dashboard.panelCurrent')">{{ current.currentVersion }}</XInfoRow>
      <XInfoRow v-if="current.updateAvailable" :label="t('dashboard.panelLatest')" accent>
        <XStatusDot size="sm" blink />{{ current.latestVersion }}
      </XInfoRow>
      <XInfoRow v-else :label="t('dashboard.panelUpToDate')" accent>
        <XChip tone="ok">{{ t('dashboard.panelUpdated') }}</XChip>
      </XInfoRow>
    </div>

    <template #footer>
      <XButton variant="primary" icon="arrowUp" :loading="updating" :disabled="!current.updateAvailable" @click="update">
        {{ updating ? t('dashboard.panelUpdating') : t('dashboard.panelUpdateRun') }}
      </XButton>
    </template>
  </XModal>
</template>

<style scoped>
.panel-update__rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>

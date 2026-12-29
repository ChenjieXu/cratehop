<script setup lang="ts">
import { ref, computed, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { Server, Plus, Pencil, ShieldCheck, Cable, Trash2, LoaderCircle } from 'lucide-vue-next'
import { useHostStore, useEndpointProbe, fingerprintPattern, isStaleConfig } from '@/stores/host'
import { models } from '../../wailsjs/go/models'
import Dialog from './ui/Dialog.vue'

const { t } = useI18n()
const hosts = useHostStore()
const open = ref(false)
const saving = ref(false)
const error = ref('')
const deleting = ref(false)
function blank() {
  return new models.Host({ id:'', name:'', host:'', port:22, user:'', authMethod:'password',
    password:'', keyPath:'', hostKeyFingerprint:'', isDefault:false })
}
const form = ref(blank())
const fingerprint = ref<HTMLInputElement>()
const confirmation = ref<HTMLInputElement>()
const { busy, observed, confirmed, error:probeError, canProbe, probe, apply, discard } = useEndpointProbe(form)
const original = computed(() => hosts.hosts.find(h => h.id===form.value.id))
const sameEndpoint = computed(() => original.value?.host===form.value.host && original.value.port===form.value.port)
const keepPassword = computed(() => sameEndpoint.value && original.value?.authMethod === 'password'
  && original.value.user === form.value.user)

function edit(host?:models.Host) {
  form.value = host ? new models.Host({ ...host, password:'' }) : blank()
  error.value = ''
  deleting.value = false
  open.value = true
}
function close() {
  if (saving.value) return
  open.value = false
  form.value = blank()
}
async function preview() {
  error.value = ''
  await probe()
  await nextTick()
  confirmation.value?.focus()
}
function finishPreview(useKey: boolean) {
  if (useKey) apply()
  else discard()
  nextTick(() => fingerprint.value?.focus())
}
async function save() {
  if (saving.value || busy.value || observed.value) return
  saving.value = true
  error.value = ''
  try {
    const host = new models.Host({ ...form.value })
    if (host.authMethod==='key') host.password = ''
    else host.keyPath = ''
    if (deleting.value) await hosts.deleteHost(host.id)
    else if (host.id) await hosts.updateHost(host)
    else await hosts.addHost(host)
    open.value = false
    form.value = blank()
  } catch (e) { error.value = String(e) }
  finally { saving.value = false }
}
</script>
<template>
  <div class="targets">
    <div v-for="h in hosts.hosts" :key="h.id" class="target" :class="{chosen:h.id===hosts.currentHostId}">
      <button :aria-pressed="h.id===hosts.currentHostId" @click="hosts.selectHost(h.id)">
        <Server /><span><b>{{ h.name }}</b><small>{{ h.user }}@{{ h.host }}:{{ h.port }}</small></span>
      </button>
      <button :title="t('hosts.manageTitle')" @click="edit(h)"><Pencil /></button>
    </div>
  </div>
  <p v-if="hosts.loadFailed" role="alert" class="note text-destructive">{{ t('hosts.loadFailed') }}</p>
  <div v-else class="host-actions">
    <button class="new-host" @click="edit()"><Plus />{{ t('sidebar.addHost') }}</button>
    <button v-if="hosts.currentHost" class="test-host" :disabled="hosts.connectionStatus==='testing'" @click="hosts.testConnection">
      <LoaderCircle v-if="hosts.connectionStatus==='testing'" class="animate-spin"/>
      <ShieldCheck v-else-if="hosts.connectionStatus==='success'" class="text-success"/><Cable v-else/>
      {{ hosts.connectionStatus==='success' ? t('sidebar.connected') : t('hosts.testConnection') }}
    </button>
  </div>
  <p v-if="hosts.connectionError" role="alert" class="note text-destructive">{{ isStaleConfig(hosts.connectionError) ? t('hosts.stale') : hosts.connectionError }}</p>
  <Dialog :open="open" :title="form.id ? t('hosts.manageTitle') : t('sidebar.addHost')" @update:open="close">
    <form class="host-form" @submit.prevent="save">
      <template v-if="!deleting">
        <label>{{ t('hosts.name') }}<input v-model.trim="form.name" autofocus required :placeholder="t('hosts.example')" /></label>
        <label>{{ t('hosts.user') }}<input v-model.trim="form.user" required placeholder="deploy" /></label>
        <label>{{ t('hosts.host') }}<input v-model.trim="form.host" required placeholder="server.example.org" /></label>
        <label>{{ t('hosts.port') }}<input v-model.number="form.port" required type="number" min="1" max="65535" /></label>
        <label>{{ t('hosts.authMethod') }}<select v-model="form.authMethod">
          <option value="key">{{ t('hosts.authKey') }}</option><option value="password">{{ t('hosts.password') }}</option>
        </select></label>
        <label v-if="form.authMethod==='password'">{{ t('hosts.password') }}
          <input v-model="form.password" type="password" autocomplete="new-password" :required="!keepPassword" :placeholder="keepPassword ? t('work.keep') : ''"/>
        </label>
        <label v-else>{{ t('hosts.keyPath') }}<input v-model.trim="form.keyPath" required placeholder="/path/to/id_ed25519" /></label>
        <div class="wide key-field">
          <div class="key-header">
            <label for="host-pin">{{ t('work.key') }}</label>
            <button v-if="!observed && !busy" type="button" :disabled="!canProbe || saving" @click="preview">
              <ShieldCheck />{{ t('work.probe') }}
            </button>
            <button v-else type="button" @click="finishPreview(false)">
              <LoaderCircle v-if="busy" class="animate-spin" />{{ t('hosts.discard') }}
            </button>
          </div>
          <input id="host-pin" ref="fingerprint" v-model.trim="form.hostKeyFingerprint" placeholder="SHA256:…"
            :pattern="fingerprintPattern" :readonly="busy || !!observed" autocomplete="off" spellcheck="false"
            aria-describedby="pin-info" :title="t('hosts.invalidKey')" />
          <p id="pin-info" class="note">{{ t('work.trust') }}</p>
          <p v-if="probeError" role="alert" class="text-destructive break-all">{{ probeError==='invalid' ? t('hosts.invalidKey') : probeError }}</p>
          <div v-if="observed" class="preview">
            <p role="status">{{ t('hosts.unverified') }} · {{ form.host }}:{{ form.port }}</p>
            <code>{{ observed }}</code>
            <p v-if="form.hostKeyFingerprint && observed !== form.hostKeyFingerprint" role="alert" class="text-destructive">{{ t('hosts.mismatch') }}</p>
            <label><input ref="confirmation" v-model="confirmed" type="checkbox" />{{ t('hosts.verified') }}</label>
            <button class="action" type="button" :disabled="!confirmed" @click="finishPreview(true)">{{ t('hosts.applyKey') }}</button>
          </div>
        </div>
        <label class="wide flex gap-2"><input v-model="form.isDefault" type="checkbox" />{{ t('hosts.default') }}</label>
      </template>
      <p v-else class="wide">{{ t('work.confirmDelete') }} {{ form.name }}?</p>
      <p v-if="error" role="alert" class="wide text-destructive break-all">{{ isStaleConfig(error) ? t('hosts.stale') : error }}</p>
      <div class="wide flex items-center gap-2 justify-end">
        <button v-if="form.id && !deleting" type="button" class="action danger mr-auto" :title="t('work.remove')" :disabled="saving" @click="discard(); deleting=true"><Trash2 /></button>
        <button type="button" class="action" :disabled="saving" @click="close">{{ t('work.cancel') }}</button>
        <button class="action" :class="deleting ? 'danger' : 'primary'" :disabled="saving || busy || !!observed">{{ t(deleting ? 'work.remove' : form.id ? 'hosts.update' : 'hosts.add') }}</button>
      </div>
    </form>
  </Dialog>
</template>


<style scoped>
.key-header,.key-header button,.preview label {display:flex;align-items:center;gap:6px}
.key-header {justify-content:space-between}
.key-header button {color:var(--color-primary);font-size:13px}
.key-field .note {margin:6px 0 0}
.preview {margin-top:10px;padding:12px;border-radius:9px;background:var(--soft);border:1px solid var(--color-border);font-size:12px;overflow-wrap:anywhere}
.preview code {display:block;color:var(--color-foreground);margin:5px 0;user-select:all}
.preview label {margin:9px 0;cursor:pointer}
.preview button {font-size:12px;height:30px}
</style>

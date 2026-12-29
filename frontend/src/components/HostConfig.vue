<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Server, Plus, Pencil, ShieldCheck, Cable, Trash2, LoaderCircle } from 'lucide-vue-next'
import { useHostStore } from '@/stores/host'
import { models } from '../../wailsjs/go/models'
import { ProbeHostKey } from '../../wailsjs/go/main/App'
import Dialog from './ui/Dialog.vue'

const { t } = useI18n()
const hosts = useHostStore()
const open = ref(false)
const saving = ref(false)
const error = ref('')
const observed = ref('')
const deleting = ref(false)
function blank() {
  return new models.Host({ id:'', name:'', host:'', port:22, user:'', authMethod:'password',
    password:'', keyPath:'', hostKeyFingerprint:'', isDefault:false })
}
const form = ref(blank())
const original = computed(() => hosts.hosts.find(h => h.id===form.value.id))
const sameEndpoint = computed(() => original.value?.host===form.value.host && original.value.port===form.value.port)
function edit(host?:models.Host) {
  form.value = host ? new models.Host({ ...host, password:'' }) : blank()
  observed.value = error.value = ''
  deleting.value = false
  open.value = true
}
function close() {
  open.value = false
  form.value = blank()
}
async function probe() {
  const id = form.value.id
  error.value = ''
  try {
    const key = await ProbeHostKey(id)
    if (id === form.value.id && sameEndpoint.value) observed.value = key
  } catch (e) { if (id===form.value.id) error.value = String(e) }
}
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    const host = new models.Host({ ...form.value })
    if (host.authMethod==='key') host.password = ''
    else host.keyPath = ''
    if (deleting.value) await hosts.deleteHost(host.id)
    else if (host.id) await hosts.updateHost(host)
    else await hosts.addHost(host)
    close()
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
  <button class="new-host" @click="edit()"><Plus />{{ t('sidebar.addHost') }}</button>
  <button v-if="hosts.currentHost" class="test-host" :disabled="hosts.connectionStatus==='testing'" @click="hosts.testConnection">
    <LoaderCircle v-if="hosts.connectionStatus==='testing'" class="animate-spin"/>
    <ShieldCheck v-else-if="hosts.connectionStatus==='success'" class="text-success"/><Cable v-else/>
    {{ hosts.connectionStatus==='success' ? t('sidebar.connected') : t('hosts.testConnection') }}
  </button>
  <p v-if="hosts.connectionError" role="alert" class="note text-destructive">{{ hosts.connectionError }}</p>
  <Dialog :open="open" :title="form.id ? t('hosts.manageTitle') : t('sidebar.addHost')" @update:open="close">
    <form class="host-form" @submit.prevent="save">
      <template v-if="!deleting">
        <label>{{ t('hosts.name') }}<input v-model.trim="form.name" required placeholder="Production" /></label>
        <label>{{ t('hosts.user') }}<input v-model.trim="form.user" required placeholder="deploy" /></label>
        <label>{{ t('hosts.host') }}<input v-model.trim="form.host" required placeholder="server.example.org" /></label>
        <label>{{ t('hosts.port') }}<input v-model.number="form.port" required type="number" min="1" max="65535" /></label>
        <label>{{ t('hosts.authMethod') }}<select v-model="form.authMethod">
          <option value="key">{{ t('hosts.authKey') }}</option><option value="password">{{ t('hosts.password') }}</option>
        </select></label>
        <label v-if="form.authMethod==='password'">{{ t('hosts.password') }}
          <input v-model="form.password" type="password" autocomplete="new-password" :required="!sameEndpoint || original?.authMethod!=='password' || original?.user!==form.user" :placeholder="form.id ? t('work.keep') : ''"/>
        </label>
        <label v-else>{{ t('hosts.keyPath') }}<input v-model.trim="form.keyPath" required placeholder="/path/to/id_ed25519" /></label>
        <label class="wide">{{ t('work.key') }}
          <input v-model.trim="form.hostKeyFingerprint" placeholder="SHA256:…" pattern="SHA256:[A-Za-z0-9+/]{43}" />
        </label>
        <p class="wide note">{{ t('work.trust') }}</p>
        <button v-if="sameEndpoint" type="button" class="action wide" @click="probe"><ShieldCheck />{{ t('work.probe') }}</button>
        <code v-if="observed && sameEndpoint" class="wide note">{{ observed }}</code>
        <label class="wide flex gap-2"><input v-model="form.isDefault" type="checkbox" />{{ t('hosts.default') }}</label>
      </template>
      <p v-else class="wide">{{ t('work.confirmDelete') }} {{ form.name }}?</p>
      <p v-if="error" role="alert" class="wide text-destructive break-all">{{ error }}</p>
      <div class="wide flex items-center gap-2 justify-end">
        <button v-if="form.id && !deleting" type="button" class="action danger mr-auto" :title="t('work.remove')" @click="deleting=true"><Trash2 /></button>
        <button type="button" class="action" @click="close">{{ t('work.cancel') }}</button>
        <button class="action" :class="deleting ? 'danger' : 'primary'" :disabled="saving">{{ t(deleting ? 'work.remove' : form.id ? 'hosts.update' : 'hosts.add') }}</button>
      </div>
    </form>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  listUsers,
  me,
  listFolderShares,
  listFileShares,
  shareFolder,
  shareFile,
  unshareFolder,
  unshareFile,
  getFilePublicLink,
  enableFilePublicLink,
  disableFilePublicLink,
  getFolderPublicLink,
  enableFolderPublicLink,
  disableFolderPublicLink,
  type AuthUser,
  type PublicLinkInfo,
  type ShareItem,
  type UserListItem
} from '../api'

const props = defineProps<{ open: boolean; resourceType: 'folder' | 'file'; resourceId: number; title: string }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'changed'): void }>()

const loading = ref(false)
const error = ref<string | null>(null)

const shares = ref<ShareItem[]>([])

const owner = ref<AuthUser | null>(null)
const ownerLoading = ref(false)

const userQuery = ref('')
const userLoading = ref(false)
const users = ref<UserListItem[]>([])

const selectedUserId = ref<number | null>(null)
const permission = ref<'view' | 'edit'>('view')

const addPermMenuOpen = ref(false)
const rowPermMenuUserId = ref<number | null>(null)

const linkNotice = ref<string | null>(null)
let linkNoticeTimer: number | null = null

const publicLink = ref<PublicLinkInfo | null>(null)
const publicLinkLoading = ref(false)
const generalAccessMenuOpen = ref(false)

const selectedUser = computed(() => users.value.find((u) => u.id === selectedUserId.value) ?? null)

const sharesExcludingOwner = computed(() => {
  const ownerId = owner.value?.id
  if (!ownerId) return shares.value
  return shares.value.filter((s) => s.userId !== ownerId)
})

const suggestedUsers = computed(() => {
  const q = userQuery.value.trim().toLowerCase()
  if (!q) return []
  return users.value
    .filter((u) => {
      const name = (u.displayName ?? '').toLowerCase()
      const email = (u.email ?? '').toLowerCase()
      return name.includes(q) || email.includes(q)
    })
    .slice(0, 8)
})

function pickSuggestedUser(u: UserListItem) {
  selectedUserId.value = u.id
  // Show a clean text in the input (like a "chip" feel without implementing chips).
  userQuery.value = `${u.displayName} (${u.email})`
}

function clearPickedUser() {
  selectedUserId.value = null
  userQuery.value = ''
}

function permissionLabel(p: 'view' | 'edit') {
  return p === 'edit' ? 'Editor' : 'Viewer'
}

function closeMenus() {
  addPermMenuOpen.value = false
  rowPermMenuUserId.value = null
  generalAccessMenuOpen.value = false
}

function toggleAddPermMenu() {
  addPermMenuOpen.value = !addPermMenuOpen.value
  if (addPermMenuOpen.value) rowPermMenuUserId.value = null
}

function setAddPermission(p: 'view' | 'edit') {
  permission.value = p
  addPermMenuOpen.value = false
}

async function onChangeExistingPermission(s: ShareItem, p: 'view' | 'edit') {
  // Update permission for an existing share.
  pickShare({ ...s, permission: p })
  rowPermMenuUserId.value = null
  await onAddOrUpdateShare()
}

function initials(name?: string | null) {
  const n = (name ?? '').trim()
  if (!n) return 'U'
  const parts = n.split(/\s+/g).filter(Boolean)
  const a = parts[0]?.[0] ?? 'U'
  const b = parts.length > 1 ? parts[parts.length - 1]?.[0] ?? '' : ''
  return (a + b).toUpperCase()
}

async function writeClipboardText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.left = '-9999px'
      ta.style.top = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      const ok = document.execCommand('copy')
      ta.remove()
      return ok
    } catch {
      return false
    }
  }
}

function setLinkNotice(msg: string) {
  linkNotice.value = msg
  if (linkNoticeTimer) window.clearTimeout(linkNoticeTimer)
  linkNoticeTimer = window.setTimeout(() => {
    linkNotice.value = null
    linkNoticeTimer = null
  }, 1800)
}

function buildShareLink(): string {
  // Best-effort: preserve current host/path and express selection via query.
  // The main app already understands ?folder and ?file.
  const url = new URL(window.location.href)
  if (props.resourceType === 'file') {
    url.searchParams.set('file', props.title)
  } else {
    url.searchParams.delete('file')
  }
  // Folder path comes from current location (the app updates it when you open/select).
  return `${url.origin}${url.pathname}?${url.searchParams.toString()}${url.hash}`
}

async function onCopyLink() {
  const link = publicLink.value?.enabled && publicLink.value?.url ? publicLink.value.url : buildShareLink()
  const ok = await writeClipboardText(link)
  setLinkNotice(ok ? 'Link copied' : 'Copy failed')
}

function pickShare(s: ShareItem) {
  // Ensure the selected user exists in the dropdown options.
  if (s.user && !users.value.some((u) => u.id === s.userId)) {
    users.value = [s.user, ...users.value]
  }
  selectedUserId.value = s.userId
  permission.value = s.permission
}

async function refreshShares() {
  if (!props.open) return
  loading.value = true
  error.value = null
  try {
    shares.value =
      props.resourceType === 'folder'
        ? await listFolderShares(props.resourceId)
        : await listFileShares(props.resourceId)
  } catch (e: any) {
    error.value = e?.message ?? String(e)
    shares.value = []
  } finally {
    loading.value = false
  }
}

async function refreshOwner() {
  if (!props.open) return
  ownerLoading.value = true
  try {
    owner.value = await me()
  } catch {
    owner.value = null
  } finally {
    ownerLoading.value = false
  }
}

async function refreshUsers() {
  userLoading.value = true
  try {
    users.value = await listUsers(userQuery.value)
  } catch (e: any) {
    error.value = e?.message ?? String(e)
    users.value = []
  } finally {
    userLoading.value = false
  }
}

async function refreshPublicLink() {
  if (!props.open) return
  publicLinkLoading.value = true
  try {
    publicLink.value =
      props.resourceType === 'file'
        ? await getFilePublicLink(props.resourceId)
        : await getFolderPublicLink(props.resourceId)
  } catch {
    publicLink.value = { enabled: false }
  } finally {
    publicLinkLoading.value = false
  }
}

async function setGeneralAccess(mode: 'restricted' | 'anyone') {
  generalAccessMenuOpen.value = false
  error.value = null
  publicLinkLoading.value = true
  try {
    if (mode === 'restricted') {
      if (props.resourceType === 'file') await disableFilePublicLink(props.resourceId)
      else await disableFolderPublicLink(props.resourceId)
      publicLink.value = { enabled: false }
    } else {
      publicLink.value =
        props.resourceType === 'file'
          ? await enableFilePublicLink(props.resourceId)
          : await enableFolderPublicLink(props.resourceId)
    }
  } catch (e: any) {
    error.value = e?.message ?? String(e)
  } finally {
    publicLinkLoading.value = false
  }
}

watch(
  () => [props.open, props.resourceType, props.resourceId] as const,
  () => {
    if (!props.open) return
    void refreshShares()
    void refreshUsers()
    void refreshOwner()
    void refreshPublicLink()
  }
)

watch(
  () => userQuery.value,
  () => {
    if (!props.open) return
    const t = window.setTimeout(() => void refreshUsers(), 250)
    return () => window.clearTimeout(t)
  }
)

onMounted(() => {
  if (props.open) {
    void refreshShares()
    void refreshUsers()
    void refreshOwner()
    void refreshPublicLink()
  }
})

async function onAddOrUpdateShare() {
  if (!selectedUserId.value) return
  error.value = null
  loading.value = true
  try {
    if (props.resourceType === 'folder') {
      await shareFolder(props.resourceId, selectedUserId.value, permission.value)
    } else {
      await shareFile(props.resourceId, selectedUserId.value, permission.value)
    }
    clearPickedUser()
    permission.value = 'view'
    closeMenus()
    await refreshShares()
    emit('changed')
  } catch (e: any) {
    error.value = e?.message ?? String(e)
  } finally {
    loading.value = false
  }
}

async function onRemoveShare(userId: number) {
  error.value = null
  loading.value = true
  try {
    if (props.resourceType === 'folder') await unshareFolder(props.resourceId, userId)
    else await unshareFile(props.resourceId, userId)
    if (rowPermMenuUserId.value === userId) rowPermMenuUserId.value = null
    await refreshShares()
    emit('changed')
  } catch (e: any) {
    error.value = e?.message ?? String(e)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="sdRoot" @keydown.esc="emit('close')">
      <div class="sdBackdrop" @pointerdown="emit('close')" />
      <div class="sdModal" @pointerdown="closeMenus">
        <div class="sdHeader">
          <div style="min-width: 0">
            <div class="sdHeaderTitle">Share</div>
            <div class="sdHeaderSub" :title="title">“{{ title }}”</div>
          </div>
          <div class="sdHeaderActions">
            <button class="sdIconBtn" type="button" title="Help" aria-label="Help">?</button>
            <button class="sdIconBtn" type="button" title="Settings" aria-label="Settings">⚙</button>
            <button class="sdIconBtn" type="button" title="Close" aria-label="Close" @click="emit('close')">✕</button>
          </div>
        </div>

        <div class="sdAdd">
          <div class="sdAddBox">
            <input v-model="userQuery" class="sdAddInput" placeholder="Add people, groups, spaces" />
            <button v-if="selectedUserId" class="sdChipX" type="button" title="Clear" @click="clearPickedUser">✕</button>
            <div v-if="userLoading" class="sdSuggest muted">Loading…</div>
            <div v-else-if="suggestedUsers.length" class="sdSuggest">
              <button v-for="u in suggestedUsers" :key="u.id" class="sdSuggestItem" type="button"
                @click="pickSuggestedUser(u)">
                <span class="sdAvatar">{{ initials(u.displayName) }}</span>
                <span style="min-width: 0">
                  <div class="sdSugName">{{ u.displayName }}</div>
                  <div class="sdSugEmail">{{ u.email }}</div>
                </span>
              </button>
            </div>
          </div>

          <div class="sdPermWrap" @pointerdown.stop>
            <button class="sdPermBtn" type="button" :disabled="loading" @click="toggleAddPermMenu">
              {{ permissionLabel(permission) }}
              <span class="sdCaret">▾</span>
            </button>
            <div v-if="addPermMenuOpen" class="sdMenu" role="menu">
              <button class="sdMenuItem" type="button" role="menuitem" @click="setAddPermission('view')">
                Viewer
              </button>
              <button class="sdMenuItem" type="button" role="menuitem" @click="setAddPermission('edit')">
                Editor
              </button>
            </div>
          </div>
          <button class="sdShareBtn" type="button" :disabled="loading || !selectedUserId" @click="onAddOrUpdateShare">
            Share
          </button>
        </div>

        <div v-if="error" class="sdError">{{ error }}</div>

        <div class="sdSectionTitle">People with access</div>
        <div class="sdList">
          <div v-if="ownerLoading" class="muted" style="font-size: 12px">Loading…</div>
          <div v-else>
            <div v-if="owner" class="sdPerson">
              <span class="sdAvatar">{{ initials(owner.displayName) }}</span>
              <div style="min-width: 0">
                <div class="sdPersonName">{{ owner.displayName }}</div>
                <div class="sdPersonEmail">{{ owner.email }}</div>
              </div>
              <div class="sdOwnerPill">Owner</div>
              <div />
            </div>

            <div v-if="loading" class="muted" style="font-size: 12px">Loading…</div>
            <div v-else-if="sharesExcludingOwner.length === 0" class="muted" style="font-size: 12px">
              <span v-if="!owner">No people yet.</span>
            </div>
            <div v-else>
              <div v-for="s in sharesExcludingOwner" :key="s.userId" class="sdPerson">
                <span class="sdAvatar">{{ initials(s.user?.displayName ?? null) }}</span>
                <div style="min-width: 0">
                  <div class="sdPersonName">{{ s.user?.displayName ?? ('User #' + s.userId) }}</div>
                  <div class="sdPersonEmail">{{ s.user?.email }}</div>
                </div>
                <div class="sdRoleWrap" @pointerdown.stop>
                  <button class="sdRoleBtn" type="button" :disabled="loading" @click="rowPermMenuUserId = rowPermMenuUserId === s.userId ? null : s.userId">
                    {{ permissionLabel(s.permission) }}
                    <span class="sdCaret">▾</span>
                  </button>
                  <div v-if="rowPermMenuUserId === s.userId" class="sdMenu" role="menu">
                    <button class="sdMenuItem" type="button" role="menuitem" @click="onChangeExistingPermission(s, 'view')">
                      Viewer
                    </button>
                    <button class="sdMenuItem" type="button" role="menuitem" @click="onChangeExistingPermission(s, 'edit')">
                      Editor
                    </button>
                  </div>
                </div>
                <button class="sdRemove" type="button" @click="onRemoveShare(s.userId)">Remove</button>
              </div>
            </div>
          </div>
        </div>

        <div class="sdSectionTitle" style="margin-top: 14px">General access</div>
        <div class="sdGeneral">
          <div class="sdLock">{{ publicLink?.enabled ? '🌐' : '🔒' }}</div>
          <div style="min-width: 0">
            <div class="sdGeneralTitle">{{ publicLink?.enabled ? 'Anyone with the link' : 'Restricted' }}</div>
            <div class="sdGeneralSub">
              {{
                publicLink?.enabled
                  ? 'Anyone on the internet with the link can view'
                  : 'Only people with access can open with the link'
              }}
            </div>
          </div>

          <div class="sdGeneralRight" @pointerdown.stop>
            <button class="sdGeneralBtn" type="button" :disabled="publicLinkLoading" @click="generalAccessMenuOpen = !generalAccessMenuOpen">
              {{ publicLink?.enabled ? 'Anyone with the link' : 'Restricted' }}
              <span class="sdCaret">▾</span>
            </button>
            <div v-if="generalAccessMenuOpen" class="sdMenu" role="menu">
              <button class="sdMenuItem" type="button" role="menuitem" @click="setGeneralAccess('restricted')">
                Restricted
              </button>
              <button class="sdMenuItem" type="button" role="menuitem" @click="setGeneralAccess('anyone')">
                Anyone with the link
              </button>
            </div>
          </div>

          <button class="sdGeneralRole" type="button" disabled>
            Viewer
            <span class="sdCaret">▾</span>
          </button>
        </div>

        <div class="sdFooter">
          <div style="display:flex; align-items:center; gap:10px">
            <button class="sdCopy" type="button" @click="onCopyLink">Copy link</button>
            <span v-if="linkNotice" class="muted" style="font-size: 12px">{{ linkNotice }}</span>
          </div>
          <button class="sdDone" type="button" @click="emit('close')">Done</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.sdRoot { position: fixed; inset: 0; z-index: 10001; }
.sdBackdrop { position: absolute; inset: 0; background: rgba(0,0,0,0.55); }
.sdModal {
  position: absolute;
  left: 50%;
  top: 8%;
  transform: translateX(-50%);
  width: 760px;
  max-width: calc(100vw - 24px);
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: 0 20px 60px rgba(0,0,0,0.55);
  padding: 18px;
}
.sdHeader { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.sdHeaderTitle { font-size: 26px; font-weight: 650; letter-spacing: -0.01em; }
.sdHeaderSub { margin-top: 4px; color: var(--muted); font-size: 13px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 560px; }
.sdHeaderActions { display: inline-flex; align-items: center; gap: 8px; }
.sdIconBtn {
  width: 32px;
  height: 32px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  cursor: pointer;
}
.sdIconBtn:hover { background: rgba(255,255,255,0.06); }

.sdAdd { display: grid; grid-template-columns: 1fr 140px 110px; gap: 10px; margin-top: 14px; }
.sdAddBox { position: relative; }
.sdAddInput {
  width: 100%;
  padding: 12px 40px 12px 14px;
  border-radius: 10px;
  border: 2px solid rgba(37, 99, 235, 0.55);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  outline: none;
  font-size: 14px;
}
.sdChipX {
  position: absolute;
  right: 10px;
  top: 50%;
  transform: translateY(-50%);
  width: 28px;
  height: 28px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--muted);
  cursor: pointer;
}
.sdChipX:hover { background: rgba(255,255,255,0.06); }
.sdSuggest {
  position: absolute;
  left: 0;
  right: 0;
  top: calc(100% + 6px);
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
  box-shadow: 0 20px 60px rgba(0,0,0,0.35);
  overflow: hidden;
  z-index: 1;
}
.sdSuggestItem {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  color: var(--text);
  cursor: pointer;
  text-align: left;
}
.sdSuggestItem:hover { background: var(--hover); }
.sdSugName { font-size: 13px; font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.sdSugEmail { font-size: 12px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.sdPermWrap, .sdRoleWrap { position: relative; }
.sdPermBtn {
  width: 100%;
  padding: 10px 12px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.sdPermBtn:disabled { opacity: 0.6; cursor: not-allowed; }
.sdRoleBtn {
  width: 100%;
  padding: 8px 10px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.sdRoleBtn:disabled { opacity: 0.6; cursor: not-allowed; }
.sdCaret { color: var(--muted); font-size: 12px; }

.sdMenu {
  position: absolute;
  right: 0;
  top: calc(100% + 6px);
  min-width: 160px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
  box-shadow: 0 20px 60px rgba(0,0,0,0.35);
  overflow: hidden;
  z-index: 2;
}
.sdMenuItem {
  width: 100%;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  color: var(--text);
  cursor: pointer;
  text-align: left;
  font-size: 13px;
}
.sdMenuItem:hover { background: var(--hover); }
.sdShareBtn {
  padding: 10px 12px;
  border-radius: 999px;
  border: 1px solid rgba(96,165,250,0.55);
  background: rgba(96,165,250,0.18);
  color: var(--text);
  cursor: pointer;
}
.sdShareBtn:disabled { opacity: 0.55; cursor: not-allowed; }

.sdError { color: rgb(248 113 113); font-size: 12px; margin-top: 10px; }
.sdSectionTitle { margin-top: 14px; font-size: 14px; font-weight: 650; }
.sdList { margin-top: 8px; max-height: 280px; overflow: auto; }
.sdPerson {
  display: grid;
  grid-template-columns: 36px 1fr 120px 90px;
  gap: 10px;
  align-items: center;
  padding: 10px 8px;
  border-bottom: 1px solid var(--border2);
}
.sdPersonName { font-size: 13px; font-weight: 650; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.sdPersonEmail { font-size: 12px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.sdOwnerPill {
  padding: 8px 10px;
  border-radius: 999px;
  border: 1px solid rgba(59,130,246,0.45);
  background: rgba(59,130,246,0.14);
  color: var(--text);
  font-size: 13px;
  text-align: center;
}
.sdRemove {
  padding: 8px 10px;
  border-radius: 999px;
  border: 1px solid rgba(248,113,113,0.45);
  background: rgba(248,113,113,0.10);
  color: rgb(248 113 113);
  cursor: pointer;
}
.sdRemove:hover { background: rgba(248,113,113,0.14); }

.sdAvatar {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 700;
  color: var(--text);
  background: rgba(59,130,246,0.25);
  border: 1px solid rgba(59,130,246,0.35);
}

.sdGeneral {
  margin-top: 10px;
  display: grid;
  grid-template-columns: 40px 1fr 220px 140px;
  gap: 10px;
  align-items: center;
  padding: 12px 10px;
  border: 1px solid var(--border2);
  border-radius: 14px;
  background: rgba(255,255,255,0.02);
}
.sdLock { width: 34px; height: 34px; display:flex; align-items:center; justify-content:center; border-radius: 999px; border: 1px solid var(--border); background: rgba(255,255,255,0.02); }
.sdGeneralTitle { font-size: 13px; font-weight: 650; }
.sdGeneralSub { font-size: 12px; color: var(--muted); }
.sdGeneralRight { position: relative; justify-self: end; }
.sdGeneralBtn {
  padding: 8px 10px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.sdGeneralBtn:disabled { opacity: 0.6; cursor: not-allowed; }
.sdGeneralRole {
  padding: 8px 10px;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  opacity: 0.7;
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.sdFooter {
  margin-top: 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.sdCopy {
  padding: 10px 14px;
  border-radius: 999px;
  border: 1px solid rgba(96,165,250,0.55);
  background: rgba(96,165,250,0.14);
  color: var(--text);
  cursor: pointer;
}
.sdDone {
  padding: 10px 16px;
  border-radius: 999px;
  border: 1px solid rgba(96,165,250,0.65);
  background: rgba(96,165,250,0.20);
  color: var(--text);
  cursor: pointer;
}
.sdDone:hover, .sdCopy:hover { background: rgba(96,165,250,0.24); }
</style>

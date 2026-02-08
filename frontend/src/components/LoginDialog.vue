<script setup lang="ts">
import { ref } from 'vue'
import { login, register } from '../api'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'logged-in'): void }>()

const mode = ref<'login' | 'register'>('login')
const email = ref('')
const displayName = ref('')
const password = ref('')

const loading = ref(false)
const error = ref<string | null>(null)

async function onSubmit() {
  error.value = null
  loading.value = true
  try {
    if (mode.value === 'login') {
      await login(email.value, password.value)
    } else {
      await register(email.value, displayName.value, password.value)
    }
    emit('logged-in')
  } catch (e: any) {
    error.value = e?.message ?? String(e)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="ldRoot" @keydown.esc="emit('close')">
      <div class="ldBackdrop" @pointerdown="emit('close')" />
      <div class="ldModal" @pointerdown.stop>
        <div class="ldTitle">
          <strong>{{ mode === 'login' ? 'Login' : 'Register' }}</strong>
          <button class="ldX" type="button" @click="emit('close')">✕</button>
        </div>

        <div class="ldTabs">
          <button class="ldTab" :class="{ active: mode === 'login' }" type="button" @click="mode = 'login'">Login</button>
          <button class="ldTab" :class="{ active: mode === 'register' }" type="button" @click="mode = 'register'">Register</button>
        </div>

        <form class="ldForm" @submit.prevent="onSubmit">
          <label class="ldLabel">
            Email
            <input v-model="email" class="ldInput" type="email" autocomplete="username" required />
          </label>

          <label v-if="mode === 'register'" class="ldLabel">
            Display name
            <input v-model="displayName" class="ldInput" type="text" autocomplete="name" />
          </label>

          <label class="ldLabel">
            Password
            <input v-model="password" class="ldInput" type="password" autocomplete="current-password" required />
          </label>

          <div v-if="error" class="ldError">{{ error }}</div>

          <button class="ldBtn" type="submit" :disabled="loading">
            {{ loading ? 'Please wait…' : (mode === 'login' ? 'Login' : 'Create account') }}
          </button>
        </form>

        <div class="ldHint muted">
          Backend sekarang butuh token untuk semua endpoint `/api/*`.
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.ldRoot { position: fixed; inset: 0; z-index: 10000; }
.ldBackdrop { position: absolute; inset: 0; background: rgba(0,0,0,0.55); }
.ldModal {
  position: absolute;
  left: 50%;
  top: 18%;
  transform: translateX(-50%);
  width: 420px;
  max-width: calc(100vw - 24px);
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: 0 20px 60px rgba(0,0,0,0.55);
  padding: 12px;
}
.ldTitle { display: flex; align-items: center; justify-content: space-between; padding: 6px 6px 10px; }
.ldX { border: 0; background: transparent; color: var(--muted); cursor: pointer; font-size: 16px; }
.ldTabs { display: flex; gap: 8px; padding: 0 6px 10px; }
.ldTab {
  flex: 1;
  padding: 8px 10px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  cursor: pointer;
}
.ldTab.active { border-color: rgba(96,165,250,0.65); box-shadow: 0 0 0 3px rgba(96,165,250,0.18); }
.ldForm { display: grid; gap: 10px; padding: 0 6px 6px; }
.ldLabel { display: grid; gap: 6px; font-size: 12px; color: var(--muted); }
.ldInput {
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: rgba(255,255,255,0.02);
  color: var(--text);
  outline: none;
}
.ldInput:focus { border-color: rgba(96,165,250,0.65); box-shadow: 0 0 0 3px rgba(96,165,250,0.18); }
.ldError { color: rgb(248 113 113); font-size: 12px; }
.ldBtn {
  margin-top: 6px;
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid rgba(96,165,250,0.45);
  background: rgba(96,165,250,0.16);
  color: var(--text);
  cursor: pointer;
}
.ldBtn:disabled { opacity: 0.6; cursor: not-allowed; }
.ldHint { padding: 8px 6px 4px; font-size: 12px; }
</style>

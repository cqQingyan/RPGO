<script setup lang="ts">
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import ToastContainer from './components/ToastContainer.vue'
import { clearSession, currentUser, isAdmin, isAuthenticated, refreshCurrentUser, sessionToken } from './lib/session'
import { requestJSON } from './lib/api'
import { toastSuccess } from './lib/toast'

const route = useRoute()
const router = useRouter()
const inRoom = () => route.path.startsWith('/room')

async function syncUser() {
  await refreshCurrentUser()
}

async function logout() {
  try {
    await requestJSON('/api/auth/logout', { method: 'POST' })
  } catch {}
  clearSession()
  toastSuccess('已登出')
  router.push('/')
}

syncUser().catch(() => {})
</script>

<template>
  <div class="shell">
    <header class="topbar">
      <div>
        <div class="eyebrow">ENCOM · THE GRID · VERSION 2.0.1</div>
        <h1>PROGRAM ACCESS TERMINAL</h1>
        <p class="muted">WELCOME PROGRAM. ACCESS THE GRID VIA SECURE DATA STREAM.</p>
      </div>
      <div class="session-pill" :class="{ on: isAuthenticated }">
        <span class="dot" />
        <span>{{ isAuthenticated ? 'PROGRAM IDENTIFIED' : 'UNIDENTIFIED PROGRAM' }}</span>
        <span v-if="currentUser">· {{ currentUser.username.toUpperCase() }}</span>
        <span v-if="isAdmin">· SYSTEM ADMIN</span>
      </div>
    </header>

    <nav class="nav">
      <RouterLink to="/">IDENTITY DISC</RouterLink>
      <RouterLink to="/user" :class="{ 'router-link-active': inRoom() }">USER DOMAIN</RouterLink>
      <RouterLink to="/admin">SYSTEM CONTROL</RouterLink>
      <button class="ghost" type="button" @click="syncUser">SYNC DATA</button>
      <button v-if="isAuthenticated" class="ghost" type="button" @click="logout">DEREZZ</button>
      <span class="token">ENCRYPTED TOKEN: {{ sessionToken ? sessionToken.slice(0, 16).toUpperCase() + '…' : 'NOT FOUND' }}</span>
    </nav>

    <main class="content">
      <RouterView />
    </main>
    <ToastContainer />
  </div>
</template>

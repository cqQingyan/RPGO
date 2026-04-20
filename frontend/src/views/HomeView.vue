<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { clearSession, currentUser, refreshCurrentUser, setSessionToken } from '@/lib/session'
import { requestJSON, type UserAccount } from '@/lib/api'
import { toastSuccess, toastError } from '@/lib/toast'

const router = useRouter()
const registering = ref(false)
const loginUsername = ref('')
const loginPassword = ref('')
const regUsername = ref('')
const regPassword = ref('')
const regDisplayName = ref('')
const meDisplayName = ref('')
const currentPassword = ref('')
const newPassword = ref('')
const deletePassword = ref('')
const message = ref('')
const result = ref<unknown>(null)

const current = computed(() => currentUser.value)

async function runAuth<T>(action: () => Promise<T>) {
  try {
    const data = await action()
    result.value = data
    message.value = '操作成功'
    toastSuccess('操作成功')
    return data
  } catch (error) {
    const msg = error instanceof Error ? error.message : '请求失败'
    message.value = msg
    toastError(msg)
    throw error
  }
}

async function register() {
  registering.value = true
  try {
    const data = await runAuth(() => requestJSON<{ user: UserAccount; token: string }>('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify({
        username: regUsername.value,
        password: regPassword.value,
        display_name: regDisplayName.value,
      }),
    }))
    setSessionToken(data.token)
    await refreshCurrentUser()
    router.push(data.user.role === 'admin' ? '/admin' : '/user')
  } finally {
    registering.value = false
  }
}

async function login() {
  const data = await runAuth(() => requestJSON<{ user: UserAccount; token: string }>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: loginUsername.value, password: loginPassword.value }),
  }))
  setSessionToken(data.token)
  await refreshCurrentUser()
  router.push(data.user.role === 'admin' ? '/admin' : '/user')
}

async function refreshMe() {
  const user = await runAuth(() => refreshCurrentUser())
  if (user) meDisplayName.value = user.display_name
}

async function updateProfile() {
  const data = await runAuth(() => requestJSON<UserAccount>('/api/auth/me', {
    method: 'PATCH',
    body: JSON.stringify({ display_name: meDisplayName.value }),
  }))
  await refreshCurrentUser()
  return data
}

async function changePassword() {
  await runAuth(() => requestJSON<{ user: UserAccount; reauth_required: boolean }>('/api/auth/password', {
    method: 'POST',
    body: JSON.stringify({ current_password: currentPassword.value, new_password: newPassword.value }),
  }))
  clearSession()
}

async function deleteSelf() {
  await runAuth(() => requestJSON<{ deleted: boolean }>('/api/auth/me', {
    method: 'DELETE',
    body: JSON.stringify({ password: deletePassword.value }),
  }))
  clearSession()
}

function goUser() {
  router.push('/user')
}

function goAdmin() {
  router.push('/admin')
}
</script>

<template>
  <div class="grid">
    <section class="panel span-12 page-hero">
      <div>
        <div class="eyebrow">IDENTITY / AUTH GRID</div>
        <h2>GRID ACCESS</h2>
        <p class="muted">注册、登录、查看当前身份、更新资料、修改密码和删除账号都在这里完成。</p>
      </div>
      <div class="hero-badges">
        <div class="hero-badge">
          <strong>{{ current ? current.username.toUpperCase() : 'GUEST' }}</strong>
          <span>program</span>
        </div>
        <div class="hero-badge">
          <strong>{{ current?.role ?? 'LOCKED' }}</strong>
          <span>access level</span>
        </div>
        <div class="hero-badge">
          <strong>{{ current ? 'ONLINE' : 'STANDBY' }}</strong>
          <span>session</span>
        </div>
      </div>
    </section>

    <section class="panel span-7">
      <h2>认证中心</h2>
      <p class="muted">注册、登录、查看当前身份、更新资料、修改密码和删除账号都在这里。</p>

      <div class="grid">
        <div class="span-6 card stack">
          <h3>登录</h3>
          <label class="field"><span class="small">用户名</span><input v-model="loginUsername" placeholder="alice" /></label>
          <label class="field"><span class="small">密码</span><input v-model="loginPassword" type="password" placeholder="******" /></label>
          <div class="row">
            <button class="primary" @click="login">登录</button>
            <button class="secondary" @click="refreshMe">刷新身份</button>
          </div>
        </div>

        <div class="span-6 card stack">
          <h3>注册</h3>
          <label class="field"><span class="small">用户名</span><input v-model="regUsername" placeholder="new_user" /></label>
          <label class="field"><span class="small">密码</span><input v-model="regPassword" type="password" placeholder="******" /></label>
          <label class="field"><span class="small">显示名</span><input v-model="regDisplayName" placeholder="New User" /></label>
          <div class="row">
            <button class="primary" :disabled="registering" @click="register">{{ registering ? '注册中…' : '注册并登录' }}</button>
          </div>
        </div>
      </div>
    </section>

    <section class="panel span-5 stack">
      <h2>当前身份</h2>
      <div class="tag">{{ current ? `${current.username} · ${current.role}` : '未登录' }}</div>
      <pre>{{ current ?? '尚未获取身份信息' }}</pre>
      <div class="row">
        <button class="secondary" @click="goUser">去用户中心</button>
        <button class="secondary" @click="goAdmin">去管理中心</button>
      </div>
      <p class="small">{{ message }}</p>
    </section>

    <section class="panel span-12">
      <h2>账号操作</h2>
      <div class="grid">
        <div class="span-4 card stack">
          <h3>更新显示名</h3>
          <label class="field"><span class="small">新显示名</span><input v-model="meDisplayName" placeholder="更友好的名字" /></label>
          <button class="primary" @click="updateProfile">保存</button>
        </div>
        <div class="span-4 card stack">
          <h3>修改密码</h3>
          <label class="field"><span class="small">当前密码</span><input v-model="currentPassword" type="password" /></label>
          <label class="field"><span class="small">新密码</span><input v-model="newPassword" type="password" /></label>
          <button class="secondary" @click="changePassword">修改并失效旧会话</button>
        </div>
        <div class="span-4 card stack">
          <h3>删除账号</h3>
          <label class="field"><span class="small">确认密码</span><input v-model="deletePassword" type="password" /></label>
          <button class="danger" @click="deleteSelf">删除当前账号</button>
        </div>
      </div>
    </section>

    <section class="panel span-12 stack">
      <h2>最近结果</h2>
      <pre v-if="result">{{ result }}</pre>
      <div v-else class="empty-state">暂无操作结果，完成一次动作后会显示结果。</div>
    </section>
  </div>
</template>

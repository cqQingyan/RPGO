<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { requestAdminJSON, type UserAccount, type Room } from '@/lib/api'
import { toastSuccess, toastError } from '@/lib/toast'
import ConfirmModal from '@/components/ConfirmModal.vue'

const router = useRouter()

const adminKey = ref(localStorage.getItem('rpbackend.adminKey') ?? '')
const users = shallowRef<UserAccount[]>([])
const seedResult = ref<unknown>(null)
const userResult = ref<unknown>(null)
const error = ref('')

watch(adminKey, value => {
  const trimmed = value.trim()
  if (trimmed) {
    localStorage.setItem('rpbackend.adminKey', value)
  } else {
    localStorage.removeItem('rpbackend.adminKey')
  }
}, { immediate: true })

const confirmVisible = ref(false)
const confirmMsg = ref('')
let confirmResolve: ((v: boolean) => void) | null = null

function showConfirm(msg: string): Promise<boolean> {
  confirmMsg.value = msg
  confirmVisible.value = true
  return new Promise(resolve => { confirmResolve = resolve })
}
function onConfirm() { confirmVisible.value = false; confirmResolve?.(true) }
function onCancel() { confirmVisible.value = false; confirmResolve?.(false) }

async function refreshUsers() {
  try {
    users.value = await requestAdminJSON<UserAccount[]>('/api/admin/users', adminKey.value)
    error.value = ''
  } catch (err) {
    error.value = err instanceof Error ? err.message : '加载用户失败'
  }
}

const rooms = shallowRef<Room[]>([])
const roomError = ref('')

async function refreshRooms() {
  try {
    rooms.value = await requestAdminJSON<Room[]>('/api/admin/rooms', adminKey.value)
    roomError.value = ''
  } catch (err) {
    roomError.value = err instanceof Error ? err.message : '加载失败'
  }
}

const importJson = ref('')
const importResult = ref<unknown>(null)

async function importRoom() {
  if (!importJson.value.trim()) return
  try {
    const parsed = JSON.parse(importJson.value)
    const result = await requestAdminJSON<{ room?: Room }>('/api/admin/rooms/import', adminKey.value, {
      method: 'POST',
      body: JSON.stringify(parsed),
    })
    importResult.value = result
    toastSuccess('导入成功')
    importJson.value = ''
    if (result.room) {
      rooms.value = [result.room, ...rooms.value.filter(room => room.id !== result.room?.id)]
    }
  } catch (e) {
    toastError(e instanceof Error ? e.message : '导入失败')
  }
}

async function deleteRoom(roomId: string) {
  if (!await showConfirm(`确认删除房间 ${roomId} ?`)) return
  try {
    await requestAdminJSON(`/api/admin/rooms/${roomId}`, adminKey.value, { method: 'DELETE' })
    toastSuccess('房间已删除')
    rooms.value = rooms.value.filter(room => room.id !== roomId)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '删除失败')
  }
}

async function seedDemo() {
  const seeded = await requestAdminJSON<Room>('/api/admin/demo/seed', adminKey.value, {
    method: 'POST',
    body: JSON.stringify({ name: '演示房间' }),
  })
  seedResult.value = seeded
  rooms.value = [seeded, ...rooms.value.filter(room => room.id !== seeded.id)]
}

const resetPwdMap = ref<Record<string, string>>({})
const roleMap = ref<Record<string, string>>({})

const newUser = ref({ username: '', password: '', display_name: '', role: 'user' })

async function createUser() {
  if (!newUser.value.username || !newUser.value.password) { toastError('请填写用户名和密码'); return }
  try {
    const created = await requestAdminJSON<UserAccount>('/api/admin/users', adminKey.value, {
      method: 'POST',
      body: JSON.stringify(newUser.value),
    })
    toastSuccess('用户已创建')
    newUser.value = { username: '', password: '', display_name: '', role: 'user' }
    users.value = [...users.value, created]
  } catch (e) {
    toastError(e instanceof Error ? e.message : '创建失败')
  }
}

async function changeRole(userId: string) {
  const role = (roleMap.value[userId] ?? '').trim()
  if (!role) { toastError('请先选择新角色'); return }
  try {
    const updated = await requestAdminJSON<UserAccount>(`/api/admin/users/${userId}`, adminKey.value, {
      method: 'PATCH',
      body: JSON.stringify({ role }),
    })
    toastSuccess('角色已更新')
    roleMap.value[userId] = ''
    users.value = users.value.map(u => u.id === userId ? updated : u)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '更新失败')
  }
}

async function deleteUser(userId: string) {
  if (!await showConfirm(`确认删除用户 ${userId} ?`)) return
  try {
    userResult.value = await requestAdminJSON(`/api/admin/users/${userId}`, adminKey.value, { method: 'DELETE' })
    toastSuccess('用户已删除')
    users.value = users.value.filter(user => user.id !== userId)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '删除失败')
  }
}

async function resetPassword(userId: string) {
  const password = (resetPwdMap.value[userId] ?? '').trim()
  if (!password) { toastError('请先填写新密码'); return }
  try {
    userResult.value = await requestAdminJSON(`/api/admin/users/${userId}/password`, adminKey.value, {
      method: 'POST',
      body: JSON.stringify({ password }),
    })
    toastSuccess('密码已重置')
    resetPwdMap.value[userId] = ''
  } catch (e) {
    toastError(e instanceof Error ? e.message : '重置失败')
  }
}

refreshUsers().catch(() => {})
refreshRooms().catch(() => {})
</script>

<template>
  <div class="grid">
    <section class="panel span-12 page-hero">
      <div>
        <div class="eyebrow">SYSTEM / OVERRIDE / ADMIN</div>
        <h2>SYSTEM CONSOLE</h2>
        <p class="muted">管理员接口受 `ADMIN_API_KEY` 保护。这里可以查看用户、删除账号、重置密码和初始化示例房间。</p>
      </div>
      <div class="hero-badges">
        <div class="hero-badge">
          <strong>{{ users.length }}</strong>
          <span>users</span>
        </div>
        <div class="hero-badge">
          <strong>{{ rooms.length }}</strong>
          <span>rooms</span>
        </div>
        <div class="hero-badge">
          <strong>LOCKED</strong>
          <span>security</span>
        </div>
      </div>
    </section>

    <section class="panel span-5 stack">
      <h2>管理中心</h2>
      <p class="muted">管理员接口受 `ADMIN_API_KEY` 保护。这里可以查看用户、删除账号、重置密码和初始化示例房间。</p>
      <label class="field">
        <span class="small">ADMIN_API_KEY</span>
        <input v-model="adminKey" placeholder="输入管理员密钥" />
      </label>
      <div class="row">
        <button class="primary" @click="refreshUsers">刷新用户</button>
        <button class="secondary" @click="seedDemo">初始化示例房间</button>
      </div>
      <p v-if="error" class="small">{{ error }}</p>
      <h3>初始化结果</h3>
      <pre>{{ seedResult ?? '尚未执行' }}</pre>
    </section>

    <section class="panel span-7 stack">
      <h2>所有房间</h2>
      <div class="row">
        <button class="secondary" @click="refreshRooms">刷新</button>
      </div>
      <p v-if="roomError" class="small">{{ roomError }}</p>
      <div class="list">
        <div v-for="room in rooms" :key="room.id" class="item">
          <div>
            <strong>{{ room.name }}</strong>
            <div class="small">{{ room.setting || '—' }}</div>
            <div class="small muted">{{ room.id }}</div>
          </div>
          <button class="danger" @click="deleteRoom(room.id)">删除</button>
        </div>
        <div v-if="!rooms.length" class="empty-state">暂无房间</div>
      </div>
    </section>

    <section class="panel span-7 stack">
      <h2>导入房间</h2>
      <p class="small muted">将导出的 JSON 粘贴到此处，以导入房间（含消息和 RAG 文档）。</p>
      <label class="field">
        <span class="small">JSON 内容</span>
        <textarea v-model="importJson" rows="5" placeholder='{ "room": {...}, "messages": [...], "docs": [...] }'></textarea>
      </label>
      <button class="primary" @click="importRoom">导入</button>
      <pre v-if="importResult">{{ importResult }}</pre>
    </section>

    <section class="panel span-5 stack">
      <h2>新建用户</h2>
      <label class="field"><span class="small">用户名</span><input v-model="newUser.username" placeholder="new_user" /></label>
      <label class="field"><span class="small">密码</span><input v-model="newUser.password" type="password" placeholder="******" /></label>
      <label class="field"><span class="small">显示名（可选）</span><input v-model="newUser.display_name" placeholder="New User" /></label>
      <label class="field"><span class="small">角色</span>
        <select v-model="newUser.role">
          <option value="user">user</option>
          <option value="admin">admin</option>
        </select>
      </label>
      <button class="primary" @click="createUser">创建用户</button>
    </section>

    <section class="panel span-7 stack">
      <h2>用户列表</h2>
      <div class="list">
        <div v-for="user in users" :key="user.id" class="item">
          <div>
            <strong>{{ user.display_name }}</strong>
            <div class="small">@{{ user.username }} · {{ user.role }}</div>
            <div class="small muted">{{ user.id }}</div>
          </div>
          <div class="stack u-min-w-200">
            <div class="row">
              <select v-model="roleMap[user.id]" class="u-flex-1">
                <option value="">切换角色</option>
                <option value="user">user</option>
                <option value="admin">admin</option>
              </select>
              <button class="secondary" @click="changeRole(user.id)">改角色</button>
            </div>
            <input v-model="resetPwdMap[user.id]" placeholder="新密码" type="password" />
            <button class="secondary" @click="resetPassword(user.id)">重置密码</button>
            <button class="danger" @click="deleteUser(user.id)">删除账号</button>
          </div>
        </div>
      </div>
      <h3>最近操作</h3>
      <pre v-if="userResult">{{ userResult }}</pre>
      <div v-else class="empty-state">暂无操作</div>
    </section>
  </div>
  <ConfirmModal :visible="confirmVisible" :message="confirmMsg" @confirm="onConfirm" @cancel="onCancel" />
</template>

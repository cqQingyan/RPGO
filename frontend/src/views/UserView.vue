<script setup lang="ts">
import { ref, computed, shallowRef } from 'vue'
import { useRouter } from 'vue-router'
import { requestJSON, type Room, type Stats, type UserAccount } from '@/lib/api'
import { clearSession, currentUser, refreshCurrentUser } from '@/lib/session'
import { toastSuccess, toastError } from '@/lib/toast'
import ConfirmModal from '@/components/ConfirmModal.vue'

const router = useRouter()

const roomName = ref('')
const roomSetting = ref('')
const roomSummary = ref('')
const roomTags = ref('')
const loadError = ref('')
const createResult = ref<unknown>(null)
const rooms = shallowRef<Room[]>([])
const stats = ref<Stats | null>(null)
const searchQuery = ref('')
const tagFilter = ref('')

const roomSearchRows = computed(() => rooms.value.map(room => ({
  room,
  searchText: [room.name, room.setting ?? '', ...(room.tags ?? [])].join('\u0000').toLowerCase(),
  tagsLower: new Set((room.tags ?? []).map(tag => tag.toLowerCase())),
})))

const filteredRooms = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const t = tagFilter.value.trim().toLowerCase()
  if (!q && !t) return rooms.value
  return roomSearchRows.value
    .filter(({ searchText, tagsLower }) => {
      if (q && !searchText.includes(q)) return false
      if (t && !tagsLower.has(t)) return false
      return true
    })
    .map(({ room }) => room)
})

const allTags = computed(() => {
  const set = new Set<string>()
  rooms.value.forEach(r => (r.tags ?? []).forEach(t => set.add(t)))
  return [...set].sort()
})

async function refreshRooms() {
  try {
    rooms.value = await requestJSON<Room[]>('/api/user/rooms')
    loadError.value = ''
  } catch (error) {
    loadError.value = error instanceof Error ? error.message : '读取房间失败'
  }
}

async function refreshStats() {
  stats.value = await requestJSON<Stats>('/api/stats')
}

async function createRoom() {
  try {
    const created = await requestJSON<Room>('/api/user/rooms', {
      method: 'POST',
      body: JSON.stringify({
        name: roomName.value,
        setting: roomSetting.value,
        summary: roomSummary.value,
        tags: roomTags.value.split(',').map(t => t.trim()).filter(Boolean),
        max_characters: 12,
      }),
    })
    roomName.value = ''
    roomSetting.value = ''
    roomSummary.value = ''
    roomTags.value = ''
    toastSuccess('房间已创建')
    rooms.value = [created, ...rooms.value]
  } catch (e) {
    toastError(e instanceof Error ? e.message : '创建失败')
  }
}

const cloneNameMap = ref<Record<string, string>>({})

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

async function cloneRoom(roomId: string) {
  const name = (cloneNameMap.value[roomId] ?? '').trim()
  if (!name) { toastError('请先填写克隆后的房间名'); return }
  try {
    const cloned = await requestJSON<Room>(`/api/user/rooms/${roomId}/clone`, {
      method: 'POST',
      body: JSON.stringify({ name }),
    })
    cloneNameMap.value[roomId] = ''
    toastSuccess('克隆成功')
    rooms.value = [cloned, ...rooms.value]
  } catch (e) {
    toastError(e instanceof Error ? e.message : '克隆失败')
  }
}

async function simulateRoom(roomId: string) {
  try {
    const updated = await requestJSON<Room>(`/api/user/rooms/${roomId}/simulate`, { method: 'POST' })
    rooms.value = rooms.value.map(room => room.id === roomId ? updated : room)
    const s = updated.social
    toastSuccess(`Tick ${s.tick} | 和谐 ${s.harmony} 紧张 ${s.tension}${s.dominant_topic ? ' | ' + s.dominant_topic : ''}`)
  } catch (e) { toastError(e instanceof Error ? e.message : '模拟失败') }
}

async function deleteRoom(roomId: string) {
  if (!await showConfirm('确认删除该房间？此操作不可恢复。')) return
  try {
    await requestJSON(`/api/user/rooms/${roomId}`, { method: 'DELETE' })
    toastSuccess('房间已删除')
    rooms.value = rooms.value.filter(room => room.id !== roomId)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '删除失败')
  }
}

function enterRoom(roomId: string) {
  router.push(`/room/${roomId}`)
}

const profileDisplayName = ref('')
const profileCurrentPwd = ref('')
const profileNewPwd = ref('')
const deletePwd = ref('')

async function updateProfile() {
  try {
    const updated = await requestJSON<UserAccount>('/api/auth/me', {
      method: 'PATCH',
      body: JSON.stringify({ display_name: profileDisplayName.value }),
    })
    await refreshCurrentUser()
    profileDisplayName.value = updated.display_name
    toastSuccess('显示名已更新')
  } catch (e) { toastError(e instanceof Error ? e.message : '更新失败') }
}

async function changePassword() {
  if (!profileCurrentPwd.value || !profileNewPwd.value) { toastError('请填写当前密码和新密码'); return }
  try {
    await requestJSON('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify({ current_password: profileCurrentPwd.value, new_password: profileNewPwd.value }),
    })
    toastSuccess('密码已修改，请重新登录')
    clearSession()
    router.push('/')
  } catch (e) { toastError(e instanceof Error ? e.message : '修改失败') }
}

async function deleteAccount() {
  if (!await showConfirm('确认删除当前账号？此操作不可恢复。')) return
  try {
    await requestJSON('/api/auth/me', {
      method: 'DELETE',
      body: JSON.stringify({ password: deletePwd.value }),
    })
    clearSession()
    router.push('/')
  } catch (e) { toastError(e instanceof Error ? e.message : '删除失败') }
}

refreshRooms().catch(() => {})
refreshStats().catch(() => {})
if (currentUser.value) profileDisplayName.value = currentUser.value.display_name
</script>

<template>
  <div class="grid">
    <section class="panel span-12 page-hero">
      <div>
        <div class="eyebrow">ROOM / CONTROL / FLOW</div>
        <h2>USER DOMAIN</h2>
        <p class="muted">创建房间、克隆、模拟和账号设置都集中在这里，像在操作一块独立的程序区域。</p>
      </div>
      <div class="hero-badges">
        <div class="hero-badge">
          <strong>{{ rooms.length }}</strong>
          <span>rooms</span>
        </div>
        <div class="hero-badge">
          <strong>{{ filteredRooms.length }}</strong>
          <span>visible</span>
        </div>
        <div class="hero-badge">
          <strong>{{ currentUser?.username?.toUpperCase() ?? 'GUEST' }}</strong>
          <span>operator</span>
        </div>
      </div>
    </section>

    <section class="panel span-7 stack">
      <h2>用户中心</h2>
      <p class="muted">这里展示用户可用的房间操作：创建、克隆、模拟和统计查看。</p>
      <div class="grid">
        <div class="span-6 card stack">
          <h3>创建房间</h3>
          <label class="field"><span class="small">房间名</span><input v-model="roomName" placeholder="清晨的图书馆" /></label>
          <label class="field"><span class="small">场景</span><input v-model="roomSetting" placeholder="现代都市" /></label>
          <label class="field"><span class="small">摘要</span><textarea v-model="roomSummary" placeholder="说明这个房间的设定、氛围、规则"></textarea></label>
          <label class="field"><span class="small">标签（逗号分隔）</span><input v-model="roomTags" placeholder="奇幻,军事,恐怖" /></label>
          <button class="primary" @click="createRoom">创建房间</button>
        </div>
        <div class="span-6 card stack">
          <h3>统计</h3>
          <div class="row">
            <span class="tag">用户：{{ currentUser?.username ?? '未登录' }}</span>
            <span class="tag">角色：{{ currentUser?.role ?? '-' }}</span>
          </div>
          <pre>{{ stats ?? '未加载统计' }}</pre>
          <div class="row">
            <button class="secondary" @click="refreshRooms">刷新房间</button>
            <button class="secondary" @click="refreshStats">刷新统计</button>
          </div>
        </div>
      </div>
    </section>

    <section class="panel span-5 stack">
      <h2>房间列表</h2>
      <label class="field">
        <input v-model="searchQuery" placeholder="搜索房间名称 / 场景…" />
      </label>
      <label class="field" v-if="allTags.length">
        <select v-model="tagFilter">
          <option value="">全部标签</option>
          <option v-for="t in allTags" :key="t" :value="t">#{{ t }}</option>
        </select>
      </label>
      <p v-if="loadError" class="small">{{ loadError }}</p>
      <div class="list">
        <div v-for="room in filteredRooms" :key="room.id" class="item">
          <div class="u-flex-1">
            <div class="row u-wrap u-gap-xxs u-mb-xs">
              <span class="tag tag-sm" :class="'status-' + (room.status || 'active')">{{ room.status || 'active' }}</span>
              <span v-for="t in (room.tags ?? [])" :key="t" class="tag tag-sm tag-clickable" @click="tagFilter = t">#{{ t }}</span>
            </div>
            <strong>{{ room.name }}</strong>
            <div class="small">{{ room.setting || '未设置场景' }}</div>
            <div class="small muted">{{ room.summary || '无摘要' }}</div>
            <div class="small">角色：{{ room.characters?.length ?? 0 }}/{{ room.max_characters }}</div>
          </div>
          <div class="stack u-min-w-150">
            <button class="primary" @click="enterRoom(room.id)">进入房间</button>
            <input v-model="cloneNameMap[room.id]" placeholder="克隆名" />
            <button class="secondary" @click="cloneRoom(room.id)">克隆</button>
            <button class="secondary" @click="simulateRoom(room.id)">模拟一轮</button>
            <button class="danger" @click="deleteRoom(room.id)">删除</button>
          </div>
        </div>
        <div v-if="!filteredRooms.length" class="empty-state">
          {{ searchQuery ? '没有匹配的房间' : '暂无房间，先创建一个吧' }}
        </div>
      </div>
    </section>
    <section class="panel span-12">
      <h2>账号设置</h2>
      <div class="grid">
        <div class="span-4 card stack">
          <h3>修改显示名</h3>
          <label class="field"><span class="small">新显示名</span><input v-model="profileDisplayName" placeholder="更友好的名字" /></label>
          <button class="primary" @click="updateProfile">保存</button>
        </div>
        <div class="span-4 card stack">
          <h3>修改密码</h3>
          <label class="field"><span class="small">当前密码</span><input v-model="profileCurrentPwd" type="password" /></label>
          <label class="field"><span class="small">新密码</span><input v-model="profileNewPwd" type="password" /></label>
          <button class="secondary" @click="changePassword">修改并重新登录</button>
        </div>
        <div class="span-4 card stack">
          <h3>删除账号</h3>
          <label class="field"><span class="small">确认密码</span><input v-model="deletePwd" type="password" /></label>
          <button class="danger" @click="deleteAccount">删除当前账号</button>
        </div>
      </div>
    </section>
  </div>
  <ConfirmModal :visible="confirmVisible" :message="confirmMsg" @confirm="onConfirm" @cancel="onCancel" />
</template>

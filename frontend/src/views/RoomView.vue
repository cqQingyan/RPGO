<script setup lang="ts">
import { ref, nextTick, computed, shallowRef, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { requestJSON, requestResponse, type Character, type KnowledgeDocument, type Message, type Room, type RoomMetrics, type SceneState } from '@/lib/api'
import { toastSuccess, toastError } from '@/lib/toast'
import { currentUser, isAdmin } from '@/lib/session'
import ConfirmModal from '@/components/ConfirmModal.vue'

const props = defineProps({
  id: { type: String, required: true },
})
const router = useRouter()

const room = shallowRef<Room | null>(null)
const messages = shallowRef<Message[]>([])
const docs = shallowRef<KnowledgeDocument[]>([])
const error = ref('')
const msgContent = ref('')
const swarmTurns = ref(1)
const swarmResult = shallowRef<Message[]>([])
const isSwarmRunning = ref(false)
const isSavingChar = ref(false)
const isAddingChar = ref(false)
const streamingContent = ref('')
const isStreaming = ref(false)
const selectedCharId = ref('')
const metrics = ref(null as RoomMetrics | null)
const msgFilter = ref('')
const msgPageSize = 50
const msgOffset = ref(0)
const hasMoreMessages = ref(false)
const editingMessageId = ref<string | null>(null)
const editingMessageContent = ref('')
let scrollRaf: number | null = null
let roomEventsAbortController: AbortController | null = null
let roomEventsListening: Promise<void> | null = null
let roomEventsSocket: WebSocket | null = null
let roomSyncTask: Promise<void> | null = null
let roomRefreshQueued = false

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

const messageSearchRows = computed(() => messages.value.map(message => ({
  message,
  searchText: `${message.content}\u0000${message.author_name ?? ''}`.toLowerCase(),
})))

const filteredMessages = computed(() => {
  const q = msgFilter.value.trim().toLowerCase()
  if (!q) return messages.value
  return messageSearchRows.value
    .filter(({ searchText }) => searchText.includes(q))
    .map(({ message }) => message)
})

const llmCharacters = computed(() => (room.value?.characters ?? []).filter((c: Character) => c.is_llm))

const newChar = ref({ name: '', role: 'npc' as Character['role'], persona: '', memory: '', model: '', system_prompt: '', llm_api_key: '', is_llm: false })

// character editor
const editingChar = ref(null as Character | null)

// room info editor
const editingRoomInfo = ref(false)
const roomInfoDraft = ref({ name: '', setting: '', summary: '' })

// scene editor
const editingScene = ref(false)
const sceneDraft = ref<SceneState>({ location: '', mood: '', time_of_day: '', tags: [], tension: 0 })
const sceneTagsRaw = ref('')

// RAG editor
const newDoc = ref({ title: '', content: '', source: '', tags: '' })
const ragQuery = ref('')

async function loadRoom() {
  try {
    room.value = await requestJSON<Room>(`/api/user/rooms/${props.id}`)
    error.value = ''
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

async function scrollToBottom() {
  await nextTick()
  const el = document.getElementById('msg-scroll')
  if (el) el.scrollTop = el.scrollHeight
}

function scheduleScrollToBottom() {
  if (scrollRaf !== null) return
  scrollRaf = window.requestAnimationFrame(() => {
    scrollRaf = null
    void scrollToBottom()
  })
}

function delay(ms: number) {
  return new Promise<void>(resolve => setTimeout(resolve, ms))
}

async function consumeSseStream(reader: ReadableStreamDefaultReader<Uint8Array>, onPayload: (raw: string) => void | Promise<void>) {
  const decoder = new TextDecoder()
  let buffer = ''
  while (true) {
    const { done, value } = await reader.read()
    if (done) {
      return
    }
    buffer += decoder.decode(value, { stream: true })
    let newlineIndex = buffer.indexOf('\n')
    while (newlineIndex >= 0) {
      const line = buffer.slice(0, newlineIndex).trimEnd()
      buffer = buffer.slice(newlineIndex + 1)
      if (line.startsWith('data:')) {
        const raw = line.slice(5).trim()
        if (raw) {
          await onPayload(raw)
        }
      }
      newlineIndex = buffer.indexOf('\n')
    }
  }
}

async function syncRoomState() {
  if (roomSyncTask) return roomSyncTask
  roomSyncTask = (async () => {
    await Promise.allSettled([
      loadRoom(),
      loadMessages(),
      loadDocs(),
      loadMetrics(),
    ])
  })().finally(() => {
    roomSyncTask = null
  })
  return roomSyncTask
}

async function handleRoomRealtimePayload(raw: string) {
  try {
    const event = JSON.parse(raw) as { type?: string; room_id?: string }
    if (event.room_id !== props.id) return
    if (event.type === 'room.deleted') {
      roomEventsAbortController?.abort()
      toastError('房间已删除')
      router.push('/user')
      return
    }
    if (isStreaming.value) {
      roomRefreshQueued = true
      return
    }
    await syncRoomState()
  } catch {
    // Ignore malformed realtime payloads.
  }
}

async function connectRoomEvents() {
  if (roomEventsListening) return roomEventsListening
  const controller = new AbortController()
  roomEventsAbortController = controller
  roomEventsListening = (async () => {
    while (!controller.signal.aborted) {
      let socket: WebSocket | null = null
      try {
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
        const token = localStorage.getItem('rpbackend.session')?.trim() ?? ''
        const wsURL = `${protocol}//${window.location.host}/api/user/rooms/${props.id}/events?token=${encodeURIComponent(token)}`
        const opened = await new Promise<boolean>((resolve, reject) => {
          socket = new WebSocket(wsURL)
          const onOpen = () => {
            cleanup()
            resolve(true)
          }
          const onError = () => {
            cleanup()
            reject(new Error('websocket connect failed'))
          }
          const cleanup = () => {
            socket?.removeEventListener('open', onOpen)
            socket?.removeEventListener('error', onError)
          }
          socket.addEventListener('open', onOpen)
          socket.addEventListener('error', onError)
        })
        if (!opened || !socket) {
          await delay(2000)
          continue
        }
        roomEventsSocket = socket
        await new Promise<void>((resolve) => {
          if (!socket) {
            resolve()
            return
          }
          socket.onmessage = (event) => {
            if (typeof event.data === 'string') {
              void handleRoomRealtimePayload(event.data)
            }
          }
          socket.onclose = () => resolve()
          socket.onerror = () => resolve()
          controller.signal.addEventListener('abort', () => {
            try { socket?.close() } catch {}
            resolve()
          }, { once: true })
        })
        roomEventsSocket = null
        if (!controller.signal.aborted) await delay(1000)
      } catch {
        roomEventsSocket = null
        if (controller.signal.aborted) return
        await delay(2000)
      }
    }
  })().finally(() => {
    roomEventsSocket = null
    roomEventsListening = null
  })
  return roomEventsListening
}

async function loadMessages() {
  msgOffset.value = 0
  const fetched = await requestJSON<Message[]>(`/api/user/rooms/${props.id}/messages?limit=${msgPageSize}`)
  messages.value = fetched
  hasMoreMessages.value = fetched.length >= msgPageSize
  scheduleScrollToBottom()
}

async function loadMoreMessages() {
  msgOffset.value += msgPageSize
  const older = await requestJSON<Message[]>(`/api/user/rooms/${props.id}/messages?limit=${msgPageSize}&offset=${msgOffset.value}`)
  if (older.length === 0) {
    hasMoreMessages.value = false
    return
  }
  messages.value = [...older, ...messages.value]
  hasMoreMessages.value = older.length >= msgPageSize
}

function canManageMessage(message: Message) {
  return isAdmin.value || currentUser.value?.id === message.author_id
}

function startEditingMessage(message: Message) {
  editingMessageId.value = message.id
  editingMessageContent.value = message.content
}

function cancelEditingMessage() {
  editingMessageId.value = null
  editingMessageContent.value = ''
}

async function saveMessageEdit(messageId: string) {
  if (!editingMessageContent.value.trim()) {
    toastError('消息内容不能为空')
    return
  }
  try {
    const updated = await requestJSON<Message>(`/api/user/rooms/${props.id}/messages/${messageId}`, {
      method: 'PATCH',
      body: JSON.stringify({ content: editingMessageContent.value }),
    })
    messages.value = messages.value.map(msg => (msg.id === updated.id ? updated : msg))
    toastSuccess('消息已更新')
    cancelEditingMessage()
  } catch (e) {
    toastError(e instanceof Error ? e.message : '编辑失败')
  }
}

async function deleteMessage(messageId: string) {
  if (!await showConfirm('确认删除该消息？此操作不可恢复。')) return
  try {
    await requestJSON(`/api/user/rooms/${props.id}/messages/${messageId}`, { method: 'DELETE' })
    messages.value = messages.value.filter(msg => msg.id !== messageId)
    toastSuccess('消息已删除')
    if (editingMessageId.value === messageId) {
      cancelEditingMessage()
    }
  } catch (e) {
    toastError(e instanceof Error ? e.message : '删除失败')
  }
}

function formatEditedAt(timestamp?: string) {
  if (!timestamp) return ''
  const parsed = new Date(timestamp)
  if (Number.isNaN(parsed.getTime())) return ''
  return parsed.toLocaleString('zh-CN', { hour12: false })
}

async function loadMetrics() {
  try {
    metrics.value = await requestJSON<RoomMetrics>(`/api/user/rooms/${props.id}/metrics`)
  } catch {}
}

async function setStatus(status: string) {
  try {
    room.value = await requestJSON<Room>(`/api/user/rooms/${props.id}/status`, {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    })
    toastSuccess(`房间状态已设为 ${status}`)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '状态更新失败')
  }
}

async function loadDocs() {
  const query = ragQuery.value.trim()
  const path = query
    ? `/api/user/rooms/${props.id}/rag?q=${encodeURIComponent(query)}&limit=20`
    : `/api/user/rooms/${props.id}/rag`
  docs.value = await requestJSON<KnowledgeDocument[]>(path)
}

async function searchDocs() {
  try {
    await loadDocs()
  } catch (e) {
    toastError(e instanceof Error ? e.message : '语义搜索失败')
  }
}

async function clearDocSearch() {
  ragQuery.value = ''
  await loadDocs()
}

async function sendMessage() {
  if (!msgContent.value.trim()) return
  const userMessage = await requestJSON<Message>(`/api/user/rooms/${props.id}/messages`, {
    method: 'POST',
    body: JSON.stringify({ content: msgContent.value, role: 'user' }),
  })
  const userInput = msgContent.value
  msgContent.value = ''
  messages.value = [...messages.value, userMessage]
  scheduleScrollToBottom()
  await streamReply(userInput)
}

async function streamReply(userInput: string) {
  if (isStreaming.value) return
  isStreaming.value = true
  streamingContent.value = ''
  try {
    const resp = await requestResponse(`/api/user/rooms/${props.id}/stream`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ character_id: selectedCharId.value, message: userInput }),
    })
    if (!resp.ok) {
      const txt = await resp.text()
      toastError(txt || `HTTP ${resp.status}`)
      return
    }
    const reader = resp.body!.getReader()
    await consumeSseStream(reader, async raw => {
      try {
        const chunk = JSON.parse(raw) as { content?: string; error?: string; done?: boolean }
        if (chunk.error) {
          toastError(chunk.error)
          return
        }
        if (chunk.content) {
          streamingContent.value += chunk.content
          scheduleScrollToBottom()
        }
        if (chunk.done) {
          return
        }
      } catch {
        // Ignore malformed stream frames.
      }
    })
    reader.releaseLock()
  } catch (e) {
    toastError(e instanceof Error ? e.message : '流式请求失败')
  } finally {
    isStreaming.value = false
    streamingContent.value = ''
    try {
      const fresh = await requestJSON<Message[]>(`/api/user/rooms/${props.id}/messages?limit=1`)
      if (fresh.length > 0 && fresh[0].role === 'assistant') {
        messages.value = [...messages.value, fresh[0]]
        scheduleScrollToBottom()
      }
    } catch {}
    if (roomRefreshQueued) {
      roomRefreshQueued = false
      await syncRoomState()
    }
  }
}

async function exportRoom() {
  try {
    const resp = await requestResponse(`/api/user/rooms/${props.id}/export`)
    if (!resp.ok) {
      const text = await resp.text()
      toastError(text || `HTTP ${resp.status}`)
      return
    }
    const blob = await resp.blob()
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = `room-${props.id}.json`
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    URL.revokeObjectURL(url)
  } catch (e) {
    toastError(e instanceof Error ? e.message : '导出失败')
  }
}

async function clearMessages() {
  if (!await showConfirm('确认清空所有消息？此操作不可恢复。')) return
  await requestJSON(`/api/user/rooms/${props.id}/messages`, { method: 'DELETE' })
  messages.value = []
  swarmResult.value = []
}

async function runSwarm() {
  if (isSwarmRunning.value) return
  isSwarmRunning.value = true
  try {
    const generated = (await requestJSON<{ generated: Message[] }>(`/api/user/rooms/${props.id}/swarm?turns=${swarmTurns.value}`, { method: 'POST' })).generated
    swarmResult.value = generated
    messages.value = [...messages.value, ...generated]
    scheduleScrollToBottom()
    toastSuccess(`生成 ${generated.length} 条消息`)
  } catch (e) { toastError(e instanceof Error ? e.message : 'Swarm 执行失败') }
  finally { isSwarmRunning.value = false }
}

async function addCharacter() {
  if (!newChar.value.name.trim()) { toastError('请填写角色名称'); return }
  if (isAddingChar.value) return
  isAddingChar.value = true
  try {
    const updated = await requestJSON<Room>(`/api/user/rooms/${props.id}/characters`, {
      method: 'POST',
      body: JSON.stringify(newChar.value),
    })
    room.value = updated
    newChar.value = { name: '', role: 'npc', persona: '', memory: '', model: '', system_prompt: '', llm_api_key: '', is_llm: false }
    toastSuccess('角色已添加')
  } catch (e) { toastError(e instanceof Error ? e.message : '添加失败') }
  finally { isAddingChar.value = false }
}

async function saveCharacter() {
  if (!editingChar.value) return
  if (isSavingChar.value) return
  isSavingChar.value = true
  try {
    const updated = await requestJSON<Room>(`/api/user/rooms/${props.id}/characters/${editingChar.value.id}`, {
      method: 'PATCH',
      body: JSON.stringify(editingChar.value),
    })
    room.value = updated
    if (!updated.characters?.some(c => c.id === selectedCharId.value)) {
      selectedCharId.value = ''
    }
    editingChar.value = null
    toastSuccess('角色已保存')
  } catch (e) { toastError(e instanceof Error ? e.message : '保存失败') }
  finally { isSavingChar.value = false }
}

async function deleteCharacter(cid: string) {
  if (!await showConfirm('确认删除该角色？')) return
  try {
    const updated = await requestJSON<Room>(`/api/user/rooms/${props.id}/characters/${cid}`, { method: 'DELETE' })
    room.value = updated
    if (selectedCharId.value === cid || !updated.characters?.some(c => c.id === selectedCharId.value)) {
      selectedCharId.value = ''
    }
    toastSuccess('角色已删除')
  } catch (e) { toastError(e instanceof Error ? e.message : '删除失败') }
}

async function addDoc() {
  try {
    const tags = newDoc.value.tags.split(',').map(t => t.trim()).filter(Boolean)
    const created = await requestJSON<KnowledgeDocument>(`/api/user/rooms/${props.id}/rag`, {
      method: 'POST',
      body: JSON.stringify({ ...newDoc.value, tags }),
    })
    newDoc.value = { title: '', content: '', source: '', tags: '' }
    docs.value = [...docs.value, created]
    toastSuccess('文档已添加')
  } catch (e) { toastError(e instanceof Error ? e.message : '添加文档失败') }
}

async function deleteDoc(docId: string) {
  if (!await showConfirm('确认删除该文档？')) return
  try {
    await requestJSON(`/api/user/rooms/${props.id}/rag/${docId}`, { method: 'DELETE' })
    docs.value = docs.value.filter(doc => doc.id !== docId)
    toastSuccess('文档已删除')
  } catch (e) { toastError(e instanceof Error ? e.message : '删除文档失败') }
}

function startEdit(c: Character) {
  editingChar.value = { ...c }
}

async function saveRoomInfo() {
  try {
    const updated = await requestJSON<Room>(`/api/user/rooms/${props.id}`, {
      method: 'PUT',
      body: JSON.stringify({
        ...room.value,
        name: roomInfoDraft.value.name,
        setting: roomInfoDraft.value.setting,
        summary: roomInfoDraft.value.summary,
      }),
    })
    room.value = updated
    editingRoomInfo.value = false
    toastSuccess('房间信息已保存')
  } catch (e) { toastError(e instanceof Error ? e.message : '保存失败') }
}

function startEditRoomInfo() {
  if (!room.value) return
  roomInfoDraft.value = { name: room.value.name, setting: room.value.setting ?? '', summary: room.value.summary ?? '' }
  editingRoomInfo.value = true
}

async function saveScene() {
  try {
    const tags = sceneTagsRaw.value.split(',').map(t => t.trim()).filter(Boolean)
    const updated = await requestJSON<Room>(`/api/user/rooms/${props.id}`, {
      method: 'PUT',
      body: JSON.stringify({
        ...room.value,
        scene: { ...sceneDraft.value, tags },
      }),
    })
    room.value = updated
    editingScene.value = false
    toastSuccess('世界设定已保存')
  } catch (e) { toastError(e instanceof Error ? e.message : '保存失败') }
}

function startEditScene() {
  if (!room.value) return
  sceneDraft.value = { ...(room.value.scene ?? { location: '', mood: '', time_of_day: '', tags: [], tension: 0 }) }
  sceneTagsRaw.value = (room.value.scene?.tags ?? []).join(', ')
  editingScene.value = true
}

loadRoom()
loadMessages()
loadDocs()
loadMetrics()
void connectRoomEvents()

onBeforeUnmount(() => {
  roomEventsAbortController?.abort()
  try { roomEventsSocket?.close() } catch {}
  roomEventsSocket = null
  roomEventsAbortController = null
})
</script>

<template>
  <div>
    <button class="ghost" @click="router.push('/user')">← 返回房间列表</button>

    <div v-if="error" class="panel panel-error">{{ error }}</div>

    <div v-if="room" class="grid u-mt-md">
      <section class="panel span-12 page-hero">
        <div>
          <div class="eyebrow">ROOM / SCENE / LIVE OPS</div>
          <h2>{{ room.name }}</h2>
          <p class="muted">{{ room.setting || '未设置场景' }}<span v-if="room.summary"> · {{ room.summary }}</span></p>
        </div>
        <div class="hero-badges">
          <div class="hero-badge">
            <strong>{{ room.status ?? 'ACTIVE' }}</strong>
            <span>status</span>
          </div>
          <div class="hero-badge">
            <strong>{{ room.characters?.length ?? 0 }}/{{ room.max_characters }}</strong>
            <span>cast</span>
          </div>
          <div class="hero-badge">
            <strong>{{ metrics ? `T${metrics.social.tick}` : 'SYNC' }}</strong>
            <span>tick</span>
          </div>
        </div>
      </section>

      <section class="panel span-12">
        <div class="row u-row-start u-wrap u-gap-sm">
          <div class="u-flex-1">
            <h2>{{ room.name }}
              <span class="tag tag-sm u-ml-xs" :class="'status-' + (room.status ?? 'active')">
                {{ room.status ?? 'active' }}
              </span>
            </h2>
            <div class="small muted">{{ room.setting }}</div>
            <div class="small muted">{{ room.summary }}</div>
          </div>
          <div class="row u-wrap u-gap-xs">
            <span class="tag">角色 {{ room.characters?.length ?? 0 }}/{{ room.max_characters }}</span>
            <button class="ghost" @click="startEditRoomInfo">编辑信息</button>
            <button class="ghost" @click="startEditScene">编辑世界</button>
            <button class="secondary" @click="setStatus('active')" :disabled="room.status === 'active'">激活</button>
            <button class="secondary" @click="setStatus('paused')" :disabled="room.status === 'paused'">暂停</button>
            <button class="ghost" @click="setStatus('archived')" :disabled="room.status === 'archived'">归档</button>
            <button class="secondary" @click="loadMetrics">刺探状态</button>
          </div>
        </div>
        <div v-if="metrics" class="row u-wrap u-gap-xs u-mt-sm">
          <span class="tag">Tick {{ metrics.social.tick }}</span>
          <span class="tag">LLM 角色 {{ metrics.llm_count }}/{{ metrics.character_count }}</span>
          <span class="tag">和谐 {{ metrics.social.harmony }}</span>
          <span class="tag">紧张 {{ metrics.social.tension }}</span>
          <span class="tag" v-if="metrics.social.dominant_topic">主题: {{ metrics.social.dominant_topic }}</span>
          <span class="tag">场景: {{ metrics.scene.location }} / {{ metrics.scene.mood }}</span>
        </div>

        <!-- 房间基础信息编辑 -->
        <div v-if="editingRoomInfo" class="card stack u-mt-md">
          <h4>编辑房间信息</h4>
          <label class="field"><span class="small">房间名</span><input v-model="roomInfoDraft.name" /></label>
          <label class="field"><span class="small">场景</span><input v-model="roomInfoDraft.setting" /></label>
          <label class="field"><span class="small">摘要</span><textarea v-model="roomInfoDraft.summary" rows="2"></textarea></label>
          <div class="row">
            <button class="primary" @click="saveRoomInfo">保存</button>
            <button class="ghost" @click="editingRoomInfo = false">取消</button>
          </div>
        </div>

        <!-- 世界设定编辑 -->
        <div v-if="editingScene" class="card stack u-mt-md">
          <h4>编辑世界设定</h4>
          <label class="field"><span class="small">地点</span><input v-model="sceneDraft.location" placeholder="如：旧城区、宫廷、太空站" /></label>
          <label class="field"><span class="small">氛围</span><input v-model="sceneDraft.mood" placeholder="如：神秘、紧张、浪漫" /></label>
          <label class="field"><span class="small">时段</span><input v-model="sceneDraft.time_of_day" placeholder="如：黄昏、深夜、正午" /></label>
          <label class="field"><span class="small">紧张度 (0-100)</span><input type="number" v-model.number="sceneDraft.tension" min="0" max="100" /></label>
          <label class="field"><span class="small">场景标签（逗号分隔）</span><input v-model="sceneTagsRaw" placeholder="战斗,探索,对话" /></label>
          <div class="row">
            <button class="primary" @click="saveScene">保存</button>
            <button class="ghost" @click="editingScene = false">取消</button>
          </div>
        </div>
      </section>

      <!-- 角色面板 -->
      <section class="panel span-4 stack">
        <h3>角色列表</h3>
        <div class="list">
          <div v-for="c in room.characters" :key="c.id" class="item">
            <div>
              <strong>{{ c.name }}</strong>
              <div class="small">{{ c.role }}{{ c.is_llm ? ' · LLM' : '' }}</div>
              <div class="small muted">{{ c.persona }}</div>
            </div>
            <div class="stack u-min-w-100">
              <button class="secondary" @click="startEdit(c)">编辑</button>
              <button class="danger" @click="deleteCharacter(c.id)">删除</button>
            </div>
          </div>
        </div>

        <div v-if="editingChar" class="card stack">
          <h4>编辑角色</h4>
          <label class="field"><span class="small">名称</span><input v-model="editingChar.name" /></label>
          <label class="field"><span class="small">角色类型</span>
            <select v-model="editingChar.role">
              <option value="user">user</option>
              <option value="assistant">assistant</option>
              <option value="npc">npc</option>
              <option value="system">system</option>
            </select>
          </label>
          <label class="field"><span class="small">人格</span><input v-model="editingChar.persona" /></label>
          <label class="field"><span class="small">记忆</span><textarea v-model="editingChar.memory" rows="2"></textarea></label>
          <label class="field"><span class="small">系统提示（覆盖全局）</span><textarea v-model="editingChar.system_prompt" rows="2" placeholder="可选，给该角色的专属系统提示词"></textarea></label>
          <label class="field"><span class="small">模型</span><input v-model="editingChar.model" placeholder="留空用默认" /></label>
          <label class="field" v-if="editingChar.is_llm"><span class="small">LLM API Key（可选，覆盖全局）</span><input v-model="editingChar.llm_api_key" placeholder="sk-..." type="password" /></label>
          <label class="field-inline">
            <input type="checkbox" v-model="editingChar.is_llm" />
            <span class="small">LLM 角色</span>
          </label>
          <div class="row">
            <button class="primary" @click="saveCharacter" :disabled="isSavingChar">{{ isSavingChar ? '保存中…' : '保存' }}</button>
            <button class="ghost" @click="editingChar = null">取消</button>
          </div>
        </div>

        <div class="card stack">
          <h4>添加角色</h4>
          <label class="field"><span class="small">名称</span><input v-model="newChar.name" /></label>
          <label class="field"><span class="small">类型</span>
            <select v-model="newChar.role">
              <option value="user">user</option>
              <option value="assistant">assistant</option>
              <option value="npc">npc</option>
            </select>
          </label>
          <label class="field"><span class="small">人格</span><input v-model="newChar.persona" /></label>
          <label class="field"><span class="small">记忆</span><textarea v-model="newChar.memory" rows="2" placeholder="角色的初始记忆/背景"></textarea></label>
          <label class="field"><span class="small">系统提示（可选）</span><textarea v-model="newChar.system_prompt" rows="2" placeholder="给该角色的专属系统提示词"></textarea></label>
          <label class="field"><span class="small">模型</span><input v-model="newChar.model" placeholder="留空用默认" /></label>
          <label class="field" v-if="newChar.is_llm"><span class="small">LLM API Key（可选）</span><input v-model="newChar.llm_api_key" placeholder="sk-..." type="password" /></label>
          <label class="field-inline">
            <input type="checkbox" v-model="newChar.is_llm" />
            <span class="small">LLM 角色</span>
          </label>
          <button class="primary" @click="addCharacter" :disabled="isAddingChar">{{ isAddingChar ? '添加中…' : '添加' }}</button>
        </div>
      </section>

      <!-- 消息流 -->
      <section class="panel span-5 stack">
        <div class="row">
          <h3>消息流</h3>
          <div class="row">
            <button class="secondary" @click="loadMessages">刷新</button>
            <button class="ghost" @click="exportRoom">导出 JSON</button>
            <button class="danger" @click="clearMessages">清空</button>
          </div>
        </div>
        <label class="field u-mb-xs">
          <input v-model="msgFilter" placeholder="关键词搜索消息…" />
        </label>
        <div class="messages" id="msg-scroll">
          <div v-if="hasMoreMessages && !msgFilter" class="u-center u-py-xs">
            <button class="ghost button-mini" @click="loadMoreMessages">↑ 加载更多</button>
          </div>
          <div
            v-for="msg in filteredMessages"
            :key="msg.id"
            class="bubble"
            :class="msg.role"
          >
            <div class="bubble-header">
              <div class="bubble-meta">
                {{ msg.author_name || msg.role }}
                <span v-if="msg.edited_at" class="bubble-meta-edited">· 编辑于 {{ formatEditedAt(msg.edited_at) }}</span>
              </div>
              <div class="bubble-actions" v-if="canManageMessage(msg) && editingMessageId !== msg.id">
                <button class="ghost" type="button" @click="startEditingMessage(msg)">编辑</button>
                <button class="danger" type="button" @click="deleteMessage(msg.id)">删除</button>
              </div>
            </div>
            <div v-if="editingMessageId === msg.id" class="bubble-edit">
              <textarea v-model="editingMessageContent" rows="3" />
              <div class="bubble-edit-actions">
                <button class="primary" type="button" @click="saveMessageEdit(msg.id)" :disabled="!editingMessageContent.trim()">保存</button>
                <button class="ghost" type="button" @click="cancelEditingMessage">取消</button>
              </div>
            </div>
            <div v-else class="bubble-body">{{ msg.content }}</div>
          </div>
          <!-- streaming bubble -->
          <div v-if="isStreaming || streamingContent" class="bubble assistant streaming">
            <div class="bubble-meta">AI · 生成中…</div>
            <div class="bubble-body">{{ streamingContent }}<span class="cursor">▋</span></div>
          </div>
          <div v-if="!filteredMessages.length && !isStreaming" class="small muted">
            {{ msgFilter ? '没有匹配的消息' : '暂无消息' }}
          </div>
        </div>
        <label class="field">
          <span class="small">响应角色（可选）</span>
          <select v-model="selectedCharId">
            <option value="">自动选择</option>
            <option v-for="c in llmCharacters" :key="c.id" :value="c.id">
              {{ c.name }}
            </option>
          </select>
        </label>
        <label class="field">
          <span class="small">发送消息</span>
          <textarea v-model="msgContent" rows="2" placeholder="按发送后将流式生成 AI 回复" :disabled="isStreaming"></textarea>
        </label>
        <button class="primary" @click="sendMessage" :disabled="isStreaming">
          {{ isStreaming ? '生成中…' : '发送并获取回复' }}
        </button>

        <div class="card stack">
          <h4>Swarm 步骤</h4>
          <label class="field">
            <span class="small">轮数</span>
            <input type="number" v-model="swarmTurns" min="1" max="12" />
          </label>
          <button class="secondary" @click="runSwarm" :disabled="isStreaming || isSwarmRunning">{{ isSwarmRunning ? '运行中…' : '运行 Swarm' }}</button>
          <div v-if="swarmResult.length" class="small">生成 {{ swarmResult.length }} 条消息</div>
        </div>
      </section>

      <!-- RAG 文档 -->
      <section class="panel span-3 stack">
        <h3>RAG 知识库</h3>
        <div class="row u-gap-xs u-wrap">
          <input v-model="ragQuery" class="input-fluid" placeholder="语义检索关键词" @keyup.enter="searchDocs" />
          <button class="secondary" @click="searchDocs">搜索</button>
          <button class="ghost" @click="clearDocSearch" :disabled="!ragQuery.trim()">清除</button>
        </div>
        <div class="list">
          <div v-for="doc in docs" :key="doc.id" class="item">
            <div>
              <strong>{{ doc.title }}</strong>
              <div class="small muted">{{ doc.content.slice(0, 60) }}…</div>
              <div v-if="doc.match_snippet" class="small">命中片段：{{ doc.match_snippet }}</div>
              <div v-if="doc.search_score !== undefined" class="small muted">相似度：{{ doc.search_score.toFixed(3) }} · 分块数：{{ doc.chunk_count ?? 0 }}</div>
              <div class="small">{{ doc.tags?.join(', ') }}</div>
            </div>
            <button class="danger u-min-w-48" @click="deleteDoc(doc.id)">删除</button>
          </div>
          <div v-if="!docs.length" class="small muted">暂无文档</div>
        </div>

        <div class="card stack">
          <h4>添加文档</h4>
          <label class="field"><span class="small">标题</span><input v-model="newDoc.title" /></label>
          <label class="field"><span class="small">内容</span><textarea v-model="newDoc.content" rows="3"></textarea></label>
          <label class="field"><span class="small">来源</span><input v-model="newDoc.source" /></label>
          <label class="field"><span class="small">标签（逗号分隔）</span><input v-model="newDoc.tags" /></label>
          <button class="primary" @click="addDoc">添加</button>
        </div>
      </section>
    </div>
  </div>
  <ConfirmModal :visible="confirmVisible" :message="confirmMsg" @confirm="onConfirm" @cancel="onCancel" />
</template>

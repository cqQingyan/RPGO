import { ref, nextTick, computed, shallowRef, onBeforeUnmount } from 'vue';
import { useRouter } from 'vue-router';
import { requestJSON, requestResponse } from '@/lib/api';
import { toastSuccess, toastError } from '@/lib/toast';
import { currentUser, isAdmin } from '@/lib/session';
import ConfirmModal from '@/components/ConfirmModal.vue';
const props = defineProps({
    id: { type: String, required: true },
});
const router = useRouter();
const room = shallowRef(null);
const messages = shallowRef([]);
const docs = shallowRef([]);
const error = ref('');
const msgContent = ref('');
const swarmTurns = ref(1);
const swarmResult = shallowRef([]);
const isSwarmRunning = ref(false);
const isSavingChar = ref(false);
const isAddingChar = ref(false);
const streamingContent = ref('');
const isStreaming = ref(false);
const selectedCharId = ref('');
const metrics = ref(null);
const msgFilter = ref('');
const msgPageSize = 50;
const msgOffset = ref(0);
const hasMoreMessages = ref(false);
const editingMessageId = ref(null);
const editingMessageContent = ref('');
let scrollRaf = null;
let roomEventsAbortController = null;
let roomEventsListening = null;
let roomEventsSocket = null;
let roomSyncTask = null;
let roomRefreshQueued = false;
const confirmVisible = ref(false);
const confirmMsg = ref('');
let confirmResolve = null;
function showConfirm(msg) {
    confirmMsg.value = msg;
    confirmVisible.value = true;
    return new Promise(resolve => { confirmResolve = resolve; });
}
function onConfirm() { confirmVisible.value = false; confirmResolve?.(true); }
function onCancel() { confirmVisible.value = false; confirmResolve?.(false); }
const messageSearchRows = computed(() => messages.value.map(message => ({
    message,
    searchText: `${message.content}\u0000${message.author_name ?? ''}`.toLowerCase(),
})));
const filteredMessages = computed(() => {
    const q = msgFilter.value.trim().toLowerCase();
    if (!q)
        return messages.value;
    return messageSearchRows.value
        .filter(({ searchText }) => searchText.includes(q))
        .map(({ message }) => message);
});
const llmCharacters = computed(() => (room.value?.characters ?? []).filter((c) => c.is_llm));
const newChar = ref({ name: '', role: 'npc', persona: '', memory: '', model: '', system_prompt: '', llm_api_key: '', is_llm: false });
// character editor
const editingChar = ref(null);
// room info editor
const editingRoomInfo = ref(false);
const roomInfoDraft = ref({ name: '', setting: '', summary: '' });
// scene editor
const editingScene = ref(false);
const sceneDraft = ref({ location: '', mood: '', time_of_day: '', tags: [], tension: 0 });
const sceneTagsRaw = ref('');
// RAG editor
const newDoc = ref({ title: '', content: '', source: '', tags: '' });
const ragQuery = ref('');
async function loadRoom() {
    try {
        room.value = await requestJSON(`/api/user/rooms/${props.id}`);
        error.value = '';
    }
    catch (e) {
        error.value = e instanceof Error ? e.message : '加载失败';
    }
}
async function scrollToBottom() {
    await nextTick();
    const el = document.getElementById('msg-scroll');
    if (el)
        el.scrollTop = el.scrollHeight;
}
function scheduleScrollToBottom() {
    if (scrollRaf !== null)
        return;
    scrollRaf = window.requestAnimationFrame(() => {
        scrollRaf = null;
        void scrollToBottom();
    });
}
function delay(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
}
async function consumeSseStream(reader, onPayload) {
    const decoder = new TextDecoder();
    let buffer = '';
    while (true) {
        const { done, value } = await reader.read();
        if (done) {
            return;
        }
        buffer += decoder.decode(value, { stream: true });
        let newlineIndex = buffer.indexOf('\n');
        while (newlineIndex >= 0) {
            const line = buffer.slice(0, newlineIndex).trimEnd();
            buffer = buffer.slice(newlineIndex + 1);
            if (line.startsWith('data:')) {
                const raw = line.slice(5).trim();
                if (raw) {
                    await onPayload(raw);
                }
            }
            newlineIndex = buffer.indexOf('\n');
        }
    }
}
async function syncRoomState() {
    if (roomSyncTask)
        return roomSyncTask;
    roomSyncTask = (async () => {
        await Promise.allSettled([
            loadRoom(),
            loadMessages(),
            loadDocs(),
            loadMetrics(),
        ]);
    })().finally(() => {
        roomSyncTask = null;
    });
    return roomSyncTask;
}
async function handleRoomRealtimePayload(raw) {
    try {
        const event = JSON.parse(raw);
        if (event.room_id !== props.id)
            return;
        if (event.type === 'room.deleted') {
            roomEventsAbortController?.abort();
            toastError('房间已删除');
            router.push('/user');
            return;
        }
        if (isStreaming.value) {
            roomRefreshQueued = true;
            return;
        }
        await syncRoomState();
    }
    catch {
        // Ignore malformed realtime payloads.
    }
}
async function connectRoomEvents() {
    if (roomEventsListening)
        return roomEventsListening;
    const controller = new AbortController();
    roomEventsAbortController = controller;
    roomEventsListening = (async () => {
        while (!controller.signal.aborted) {
            let socket = null;
            try {
                const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
                const token = localStorage.getItem('rpbackend.session')?.trim() ?? '';
                const wsURL = `${protocol}//${window.location.host}/api/user/rooms/${props.id}/events?token=${encodeURIComponent(token)}`;
                const opened = await new Promise((resolve, reject) => {
                    socket = new WebSocket(wsURL);
                    const onOpen = () => {
                        cleanup();
                        resolve(true);
                    };
                    const onError = () => {
                        cleanup();
                        reject(new Error('websocket connect failed'));
                    };
                    const cleanup = () => {
                        socket?.removeEventListener('open', onOpen);
                        socket?.removeEventListener('error', onError);
                    };
                    socket.addEventListener('open', onOpen);
                    socket.addEventListener('error', onError);
                });
                if (!opened || !socket) {
                    await delay(2000);
                    continue;
                }
                roomEventsSocket = socket;
                await new Promise((resolve) => {
                    if (!socket) {
                        resolve();
                        return;
                    }
                    socket.onmessage = (event) => {
                        if (typeof event.data === 'string') {
                            void handleRoomRealtimePayload(event.data);
                        }
                    };
                    socket.onclose = () => resolve();
                    socket.onerror = () => resolve();
                    controller.signal.addEventListener('abort', () => {
                        try {
                            socket?.close();
                        }
                        catch { }
                        resolve();
                    }, { once: true });
                });
                roomEventsSocket = null;
                if (!controller.signal.aborted)
                    await delay(1000);
            }
            catch {
                roomEventsSocket = null;
                if (controller.signal.aborted)
                    return;
                await delay(2000);
            }
        }
    })().finally(() => {
        roomEventsSocket = null;
        roomEventsListening = null;
    });
    return roomEventsListening;
}
async function loadMessages() {
    msgOffset.value = 0;
    const fetched = await requestJSON(`/api/user/rooms/${props.id}/messages?limit=${msgPageSize}`);
    messages.value = fetched;
    hasMoreMessages.value = fetched.length >= msgPageSize;
    scheduleScrollToBottom();
}
async function loadMoreMessages() {
    msgOffset.value += msgPageSize;
    const older = await requestJSON(`/api/user/rooms/${props.id}/messages?limit=${msgPageSize}&offset=${msgOffset.value}`);
    if (older.length === 0) {
        hasMoreMessages.value = false;
        return;
    }
    messages.value = [...older, ...messages.value];
    hasMoreMessages.value = older.length >= msgPageSize;
}
function canManageMessage(message) {
    return isAdmin.value || currentUser.value?.id === message.author_id;
}
function startEditingMessage(message) {
    editingMessageId.value = message.id;
    editingMessageContent.value = message.content;
}
function cancelEditingMessage() {
    editingMessageId.value = null;
    editingMessageContent.value = '';
}
async function saveMessageEdit(messageId) {
    if (!editingMessageContent.value.trim()) {
        toastError('消息内容不能为空');
        return;
    }
    try {
        const updated = await requestJSON(`/api/user/rooms/${props.id}/messages/${messageId}`, {
            method: 'PATCH',
            body: JSON.stringify({ content: editingMessageContent.value }),
        });
        messages.value = messages.value.map(msg => (msg.id === updated.id ? updated : msg));
        toastSuccess('消息已更新');
        cancelEditingMessage();
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '编辑失败');
    }
}
async function deleteMessage(messageId) {
    if (!await showConfirm('确认删除该消息？此操作不可恢复。'))
        return;
    try {
        await requestJSON(`/api/user/rooms/${props.id}/messages/${messageId}`, { method: 'DELETE' });
        messages.value = messages.value.filter(msg => msg.id !== messageId);
        toastSuccess('消息已删除');
        if (editingMessageId.value === messageId) {
            cancelEditingMessage();
        }
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
function formatEditedAt(timestamp) {
    if (!timestamp)
        return '';
    const parsed = new Date(timestamp);
    if (Number.isNaN(parsed.getTime()))
        return '';
    return parsed.toLocaleString('zh-CN', { hour12: false });
}
async function loadMetrics() {
    try {
        metrics.value = await requestJSON(`/api/user/rooms/${props.id}/metrics`);
    }
    catch { }
}
async function setStatus(status) {
    try {
        room.value = await requestJSON(`/api/user/rooms/${props.id}/status`, {
            method: 'PATCH',
            body: JSON.stringify({ status }),
        });
        toastSuccess(`房间状态已设为 ${status}`);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '状态更新失败');
    }
}
async function loadDocs() {
    const query = ragQuery.value.trim();
    const path = query
        ? `/api/user/rooms/${props.id}/rag?q=${encodeURIComponent(query)}&limit=20`
        : `/api/user/rooms/${props.id}/rag`;
    docs.value = await requestJSON(path);
}
async function searchDocs() {
    try {
        await loadDocs();
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '语义搜索失败');
    }
}
async function clearDocSearch() {
    ragQuery.value = '';
    await loadDocs();
}
async function sendMessage() {
    if (!msgContent.value.trim())
        return;
    const userMessage = await requestJSON(`/api/user/rooms/${props.id}/messages`, {
        method: 'POST',
        body: JSON.stringify({ content: msgContent.value, role: 'user' }),
    });
    const userInput = msgContent.value;
    msgContent.value = '';
    messages.value = [...messages.value, userMessage];
    scheduleScrollToBottom();
    await streamReply(userInput);
}
async function streamReply(userInput) {
    if (isStreaming.value)
        return;
    isStreaming.value = true;
    streamingContent.value = '';
    try {
        const resp = await requestResponse(`/api/user/rooms/${props.id}/stream`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
            },
            body: JSON.stringify({ character_id: selectedCharId.value, message: userInput }),
        });
        if (!resp.ok) {
            const txt = await resp.text();
            toastError(txt || `HTTP ${resp.status}`);
            return;
        }
        const reader = resp.body.getReader();
        await consumeSseStream(reader, async (raw) => {
            try {
                const chunk = JSON.parse(raw);
                if (chunk.error) {
                    toastError(chunk.error);
                    return;
                }
                if (chunk.content) {
                    streamingContent.value += chunk.content;
                    scheduleScrollToBottom();
                }
                if (chunk.done) {
                    return;
                }
            }
            catch {
                // Ignore malformed stream frames.
            }
        });
        reader.releaseLock();
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '流式请求失败');
    }
    finally {
        isStreaming.value = false;
        streamingContent.value = '';
        try {
            const fresh = await requestJSON(`/api/user/rooms/${props.id}/messages?limit=1`);
            if (fresh.length > 0 && fresh[0].role === 'assistant') {
                messages.value = [...messages.value, fresh[0]];
                scheduleScrollToBottom();
            }
        }
        catch { }
        if (roomRefreshQueued) {
            roomRefreshQueued = false;
            await syncRoomState();
        }
    }
}
async function exportRoom() {
    try {
        const resp = await requestResponse(`/api/user/rooms/${props.id}/export`);
        if (!resp.ok) {
            const text = await resp.text();
            toastError(text || `HTTP ${resp.status}`);
            return;
        }
        const blob = await resp.blob();
        const url = URL.createObjectURL(blob);
        const anchor = document.createElement('a');
        anchor.href = url;
        anchor.download = `room-${props.id}.json`;
        document.body.appendChild(anchor);
        anchor.click();
        anchor.remove();
        URL.revokeObjectURL(url);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '导出失败');
    }
}
async function clearMessages() {
    if (!await showConfirm('确认清空所有消息？此操作不可恢复。'))
        return;
    await requestJSON(`/api/user/rooms/${props.id}/messages`, { method: 'DELETE' });
    messages.value = [];
    swarmResult.value = [];
}
async function runSwarm() {
    if (isSwarmRunning.value)
        return;
    isSwarmRunning.value = true;
    try {
        const generated = (await requestJSON(`/api/user/rooms/${props.id}/swarm?turns=${swarmTurns.value}`, { method: 'POST' })).generated;
        swarmResult.value = generated;
        messages.value = [...messages.value, ...generated];
        scheduleScrollToBottom();
        toastSuccess(`生成 ${generated.length} 条消息`);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : 'Swarm 执行失败');
    }
    finally {
        isSwarmRunning.value = false;
    }
}
async function addCharacter() {
    if (!newChar.value.name.trim()) {
        toastError('请填写角色名称');
        return;
    }
    if (isAddingChar.value)
        return;
    isAddingChar.value = true;
    try {
        const updated = await requestJSON(`/api/user/rooms/${props.id}/characters`, {
            method: 'POST',
            body: JSON.stringify(newChar.value),
        });
        room.value = updated;
        newChar.value = { name: '', role: 'npc', persona: '', memory: '', model: '', system_prompt: '', llm_api_key: '', is_llm: false };
        toastSuccess('角色已添加');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '添加失败');
    }
    finally {
        isAddingChar.value = false;
    }
}
async function saveCharacter() {
    if (!editingChar.value)
        return;
    if (isSavingChar.value)
        return;
    isSavingChar.value = true;
    try {
        const updated = await requestJSON(`/api/user/rooms/${props.id}/characters/${editingChar.value.id}`, {
            method: 'PATCH',
            body: JSON.stringify(editingChar.value),
        });
        room.value = updated;
        if (!updated.characters?.some(c => c.id === selectedCharId.value)) {
            selectedCharId.value = '';
        }
        editingChar.value = null;
        toastSuccess('角色已保存');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '保存失败');
    }
    finally {
        isSavingChar.value = false;
    }
}
async function deleteCharacter(cid) {
    if (!await showConfirm('确认删除该角色？'))
        return;
    try {
        const updated = await requestJSON(`/api/user/rooms/${props.id}/characters/${cid}`, { method: 'DELETE' });
        room.value = updated;
        if (selectedCharId.value === cid || !updated.characters?.some(c => c.id === selectedCharId.value)) {
            selectedCharId.value = '';
        }
        toastSuccess('角色已删除');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
async function addDoc() {
    try {
        const tags = newDoc.value.tags.split(',').map(t => t.trim()).filter(Boolean);
        const created = await requestJSON(`/api/user/rooms/${props.id}/rag`, {
            method: 'POST',
            body: JSON.stringify({ ...newDoc.value, tags }),
        });
        newDoc.value = { title: '', content: '', source: '', tags: '' };
        docs.value = [...docs.value, created];
        toastSuccess('文档已添加');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '添加文档失败');
    }
}
async function deleteDoc(docId) {
    if (!await showConfirm('确认删除该文档？'))
        return;
    try {
        await requestJSON(`/api/user/rooms/${props.id}/rag/${docId}`, { method: 'DELETE' });
        docs.value = docs.value.filter(doc => doc.id !== docId);
        toastSuccess('文档已删除');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除文档失败');
    }
}
function startEdit(c) {
    editingChar.value = { ...c };
}
async function saveRoomInfo() {
    try {
        const updated = await requestJSON(`/api/user/rooms/${props.id}`, {
            method: 'PUT',
            body: JSON.stringify({
                ...room.value,
                name: roomInfoDraft.value.name,
                setting: roomInfoDraft.value.setting,
                summary: roomInfoDraft.value.summary,
            }),
        });
        room.value = updated;
        editingRoomInfo.value = false;
        toastSuccess('房间信息已保存');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '保存失败');
    }
}
function startEditRoomInfo() {
    if (!room.value)
        return;
    roomInfoDraft.value = { name: room.value.name, setting: room.value.setting ?? '', summary: room.value.summary ?? '' };
    editingRoomInfo.value = true;
}
async function saveScene() {
    try {
        const tags = sceneTagsRaw.value.split(',').map(t => t.trim()).filter(Boolean);
        const updated = await requestJSON(`/api/user/rooms/${props.id}`, {
            method: 'PUT',
            body: JSON.stringify({
                ...room.value,
                scene: { ...sceneDraft.value, tags },
            }),
        });
        room.value = updated;
        editingScene.value = false;
        toastSuccess('世界设定已保存');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '保存失败');
    }
}
function startEditScene() {
    if (!room.value)
        return;
    sceneDraft.value = { ...(room.value.scene ?? { location: '', mood: '', time_of_day: '', tags: [], tension: 0 }) };
    sceneTagsRaw.value = (room.value.scene?.tags ?? []).join(', ');
    editingScene.value = true;
}
loadRoom();
loadMessages();
loadDocs();
loadMetrics();
void connectRoomEvents();
onBeforeUnmount(() => {
    roomEventsAbortController?.abort();
    try {
        roomEventsSocket?.close();
    }
    catch { }
    roomEventsSocket = null;
    roomEventsAbortController = null;
});
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (...[$event]) => {
            __VLS_ctx.router.push('/user');
        } },
    ...{ class: "ghost" },
});
if (__VLS_ctx.error) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "panel" },
        ...{ style: {} },
    });
    (__VLS_ctx.error);
}
if (__VLS_ctx.room) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "grid" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
        ...{ class: "panel span-12" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
    (__VLS_ctx.room.name);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "tag" },
        ...{ class: ('status-' + (__VLS_ctx.room.status ?? 'active')) },
        ...{ style: {} },
    });
    (__VLS_ctx.room.status ?? 'active');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (__VLS_ctx.room.setting);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (__VLS_ctx.room.summary);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "tag" },
    });
    (__VLS_ctx.room.characters?.length ?? 0);
    (__VLS_ctx.room.max_characters);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.startEditRoomInfo) },
        ...{ class: "ghost" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.startEditScene) },
        ...{ class: "ghost" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.room))
                    return;
                __VLS_ctx.setStatus('active');
            } },
        ...{ class: "secondary" },
        disabled: (__VLS_ctx.room.status === 'active'),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.room))
                    return;
                __VLS_ctx.setStatus('paused');
            } },
        ...{ class: "secondary" },
        disabled: (__VLS_ctx.room.status === 'paused'),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                if (!(__VLS_ctx.room))
                    return;
                __VLS_ctx.setStatus('archived');
            } },
        ...{ class: "ghost" },
        disabled: (__VLS_ctx.room.status === 'archived'),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.loadMetrics) },
        ...{ class: "secondary" },
    });
    if (__VLS_ctx.metrics) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "row" },
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "tag" },
        });
        (__VLS_ctx.metrics.social.tick);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "tag" },
        });
        (__VLS_ctx.metrics.llm_count);
        (__VLS_ctx.metrics.character_count);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "tag" },
        });
        (__VLS_ctx.metrics.social.harmony);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "tag" },
        });
        (__VLS_ctx.metrics.social.tension);
        if (__VLS_ctx.metrics.social.dominant_topic) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
                ...{ class: "tag" },
            });
            (__VLS_ctx.metrics.social.dominant_topic);
        }
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "tag" },
        });
        (__VLS_ctx.metrics.scene.location);
        (__VLS_ctx.metrics.scene.mood);
    }
    if (__VLS_ctx.editingRoomInfo) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "card stack" },
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
        (__VLS_ctx.roomInfoDraft.name);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
        (__VLS_ctx.roomInfoDraft.setting);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
            value: (__VLS_ctx.roomInfoDraft.summary),
            rows: "2",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "row" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (__VLS_ctx.saveRoomInfo) },
            ...{ class: "primary" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    if (!(__VLS_ctx.editingRoomInfo))
                        return;
                    __VLS_ctx.editingRoomInfo = false;
                } },
            ...{ class: "ghost" },
        });
    }
    if (__VLS_ctx.editingScene) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "card stack" },
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "如：旧城区、宫廷、太空站",
        });
        (__VLS_ctx.sceneDraft.location);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "如：神秘、紧张、浪漫",
        });
        (__VLS_ctx.sceneDraft.mood);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "如：黄昏、深夜、正午",
        });
        (__VLS_ctx.sceneDraft.time_of_day);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            type: "number",
            min: "0",
            max: "100",
        });
        (__VLS_ctx.sceneDraft.tension);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "战斗,探索,对话",
        });
        (__VLS_ctx.sceneTagsRaw);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "row" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (__VLS_ctx.saveScene) },
            ...{ class: "primary" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    if (!(__VLS_ctx.editingScene))
                        return;
                    __VLS_ctx.editingScene = false;
                } },
            ...{ class: "ghost" },
        });
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
        ...{ class: "panel span-4 stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "list" },
    });
    for (const [c] of __VLS_getVForSourceType((__VLS_ctx.room.characters))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            key: (c.id),
            ...{ class: "item" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
        (c.name);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small" },
        });
        (c.role);
        (c.is_llm ? ' · LLM' : '');
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small muted" },
        });
        (c.persona);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "stack" },
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    __VLS_ctx.startEdit(c);
                } },
            ...{ class: "secondary" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    __VLS_ctx.deleteCharacter(c.id);
                } },
            ...{ class: "danger" },
        });
    }
    if (__VLS_ctx.editingChar) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "card stack" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
        (__VLS_ctx.editingChar.name);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
            value: (__VLS_ctx.editingChar.role),
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            value: "user",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            value: "assistant",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            value: "npc",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            value: "system",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
        (__VLS_ctx.editingChar.persona);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
            value: (__VLS_ctx.editingChar.memory),
            rows: "2",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
            value: (__VLS_ctx.editingChar.system_prompt),
            rows: "2",
            placeholder: "可选，给该角色的专属系统提示词",
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "留空用默认",
        });
        (__VLS_ctx.editingChar.model);
        if (__VLS_ctx.editingChar.is_llm) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
                ...{ class: "field" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
                ...{ class: "small" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
                placeholder: "sk-...",
                type: "password",
            });
            (__VLS_ctx.editingChar.llm_api_key);
        }
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            type: "checkbox",
        });
        (__VLS_ctx.editingChar.is_llm);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "row" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (__VLS_ctx.saveCharacter) },
            ...{ class: "primary" },
            disabled: (__VLS_ctx.isSavingChar),
        });
        (__VLS_ctx.isSavingChar ? '保存中…' : '保存');
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    if (!(__VLS_ctx.editingChar))
                        return;
                    __VLS_ctx.editingChar = null;
                } },
            ...{ class: "ghost" },
        });
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "card stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
    (__VLS_ctx.newChar.name);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
        value: (__VLS_ctx.newChar.role),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "user",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "assistant",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "npc",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
    (__VLS_ctx.newChar.persona);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
        value: (__VLS_ctx.newChar.memory),
        rows: "2",
        placeholder: "角色的初始记忆/背景",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
        value: (__VLS_ctx.newChar.system_prompt),
        rows: "2",
        placeholder: "给该角色的专属系统提示词",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        placeholder: "留空用默认",
    });
    (__VLS_ctx.newChar.model);
    if (__VLS_ctx.newChar.is_llm) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
            ...{ class: "field" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "small" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
            placeholder: "sk-...",
            type: "password",
        });
        (__VLS_ctx.newChar.llm_api_key);
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        type: "checkbox",
    });
    (__VLS_ctx.newChar.is_llm);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.addCharacter) },
        ...{ class: "primary" },
        disabled: (__VLS_ctx.isAddingChar),
    });
    (__VLS_ctx.isAddingChar ? '添加中…' : '添加');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
        ...{ class: "panel span-5 stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.loadMessages) },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.exportRoom) },
        ...{ class: "ghost" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.clearMessages) },
        ...{ class: "danger" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        placeholder: "关键词搜索消息…",
    });
    (__VLS_ctx.msgFilter);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "messages" },
        id: "msg-scroll",
    });
    if (__VLS_ctx.hasMoreMessages && !__VLS_ctx.msgFilter) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ style: {} },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (__VLS_ctx.loadMoreMessages) },
            ...{ class: "ghost" },
            ...{ style: {} },
        });
    }
    for (const [msg] of __VLS_getVForSourceType((__VLS_ctx.filteredMessages))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            key: (msg.id),
            ...{ class: "bubble" },
            ...{ class: (msg.role) },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "bubble-header" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "bubble-meta" },
        });
        (msg.author_name || msg.role);
        if (msg.edited_at) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
                ...{ class: "bubble-meta-edited" },
            });
            (__VLS_ctx.formatEditedAt(msg.edited_at));
        }
        if (__VLS_ctx.canManageMessage(msg) && __VLS_ctx.editingMessageId !== msg.id) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "bubble-actions" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.room))
                            return;
                        if (!(__VLS_ctx.canManageMessage(msg) && __VLS_ctx.editingMessageId !== msg.id))
                            return;
                        __VLS_ctx.startEditingMessage(msg);
                    } },
                ...{ class: "ghost" },
                type: "button",
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.room))
                            return;
                        if (!(__VLS_ctx.canManageMessage(msg) && __VLS_ctx.editingMessageId !== msg.id))
                            return;
                        __VLS_ctx.deleteMessage(msg.id);
                    } },
                ...{ class: "danger" },
                type: "button",
            });
        }
        if (__VLS_ctx.editingMessageId === msg.id) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "bubble-edit" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea)({
                value: (__VLS_ctx.editingMessageContent),
                rows: "3",
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "bubble-edit-actions" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
                ...{ onClick: (...[$event]) => {
                        if (!(__VLS_ctx.room))
                            return;
                        if (!(__VLS_ctx.editingMessageId === msg.id))
                            return;
                        __VLS_ctx.saveMessageEdit(msg.id);
                    } },
                ...{ class: "primary" },
                type: "button",
                disabled: (!__VLS_ctx.editingMessageContent.trim()),
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
                ...{ onClick: (__VLS_ctx.cancelEditingMessage) },
                ...{ class: "ghost" },
                type: "button",
            });
        }
        else {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "bubble-body" },
            });
            (msg.content);
        }
    }
    if (__VLS_ctx.isStreaming || __VLS_ctx.streamingContent) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "bubble assistant streaming" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "bubble-meta" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "bubble-body" },
        });
        (__VLS_ctx.streamingContent);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ class: "cursor" },
        });
    }
    if (!__VLS_ctx.filteredMessages.length && !__VLS_ctx.isStreaming) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small muted" },
        });
        (__VLS_ctx.msgFilter ? '没有匹配的消息' : '暂无消息');
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
        value: (__VLS_ctx.selectedCharId),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "",
    });
    for (const [c] of __VLS_getVForSourceType((__VLS_ctx.llmCharacters))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            key: (c.id),
            value: (c.id),
        });
        (c.name);
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
        value: (__VLS_ctx.msgContent),
        rows: "2",
        placeholder: "按发送后将流式生成 AI 回复",
        disabled: (__VLS_ctx.isStreaming),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.sendMessage) },
        ...{ class: "primary" },
        disabled: (__VLS_ctx.isStreaming),
    });
    (__VLS_ctx.isStreaming ? '生成中…' : '发送并获取回复');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "card stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        type: "number",
        min: "1",
        max: "12",
    });
    (__VLS_ctx.swarmTurns);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.runSwarm) },
        ...{ class: "secondary" },
        disabled: (__VLS_ctx.isStreaming || __VLS_ctx.isSwarmRunning),
    });
    (__VLS_ctx.isSwarmRunning ? '运行中…' : '运行 Swarm');
    if (__VLS_ctx.swarmResult.length) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small" },
        });
        (__VLS_ctx.swarmResult.length);
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
        ...{ class: "panel span-3 stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        ...{ onKeyup: (__VLS_ctx.searchDocs) },
        placeholder: "语义检索关键词",
        ...{ style: {} },
    });
    (__VLS_ctx.ragQuery);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.searchDocs) },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.clearDocSearch) },
        ...{ class: "ghost" },
        disabled: (!__VLS_ctx.ragQuery.trim()),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "list" },
    });
    for (const [doc] of __VLS_getVForSourceType((__VLS_ctx.docs))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            key: (doc.id),
            ...{ class: "item" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
        (doc.title);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small muted" },
        });
        (doc.content.slice(0, 60));
        if (doc.match_snippet) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "small" },
            });
            (doc.match_snippet);
        }
        if (doc.search_score !== undefined) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "small muted" },
            });
            (doc.search_score.toFixed(3));
            (doc.chunk_count ?? 0);
        }
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small" },
        });
        (doc.tags?.join(', '));
        __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
            ...{ onClick: (...[$event]) => {
                    if (!(__VLS_ctx.room))
                        return;
                    __VLS_ctx.deleteDoc(doc.id);
                } },
            ...{ class: "danger" },
            ...{ style: {} },
        });
    }
    if (!__VLS_ctx.docs.length) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "small muted" },
        });
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "card stack" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
    (__VLS_ctx.newDoc.title);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
        value: (__VLS_ctx.newDoc.content),
        rows: "3",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
    (__VLS_ctx.newDoc.source);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "small" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({});
    (__VLS_ctx.newDoc.tags);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (__VLS_ctx.addDoc) },
        ...{ class: "primary" },
    });
}
/** @type {[typeof ConfirmModal, ]} */ ;
// @ts-ignore
const __VLS_0 = __VLS_asFunctionalComponent(ConfirmModal, new ConfirmModal({
    ...{ 'onConfirm': {} },
    ...{ 'onCancel': {} },
    visible: (__VLS_ctx.confirmVisible),
    message: (__VLS_ctx.confirmMsg),
}));
const __VLS_1 = __VLS_0({
    ...{ 'onConfirm': {} },
    ...{ 'onCancel': {} },
    visible: (__VLS_ctx.confirmVisible),
    message: (__VLS_ctx.confirmMsg),
}, ...__VLS_functionalComponentArgsRest(__VLS_0));
let __VLS_3;
let __VLS_4;
let __VLS_5;
const __VLS_6 = {
    onConfirm: (__VLS_ctx.onConfirm)
};
const __VLS_7 = {
    onCancel: (__VLS_ctx.onCancel)
};
var __VLS_2;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['grid']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-12']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-4']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['list']} */ ;
/** @type {__VLS_StyleScopedClasses['item']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-5']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['messages']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-header']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-meta']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-meta-edited']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-actions']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-edit']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-edit-actions']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-body']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble']} */ ;
/** @type {__VLS_StyleScopedClasses['assistant']} */ ;
/** @type {__VLS_StyleScopedClasses['streaming']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-meta']} */ ;
/** @type {__VLS_StyleScopedClasses['bubble-body']} */ ;
/** @type {__VLS_StyleScopedClasses['cursor']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-3']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['ghost']} */ ;
/** @type {__VLS_StyleScopedClasses['list']} */ ;
/** @type {__VLS_StyleScopedClasses['item']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            ConfirmModal: ConfirmModal,
            router: router,
            room: room,
            docs: docs,
            error: error,
            msgContent: msgContent,
            swarmTurns: swarmTurns,
            swarmResult: swarmResult,
            isSwarmRunning: isSwarmRunning,
            isSavingChar: isSavingChar,
            isAddingChar: isAddingChar,
            streamingContent: streamingContent,
            isStreaming: isStreaming,
            selectedCharId: selectedCharId,
            metrics: metrics,
            msgFilter: msgFilter,
            hasMoreMessages: hasMoreMessages,
            editingMessageId: editingMessageId,
            editingMessageContent: editingMessageContent,
            confirmVisible: confirmVisible,
            confirmMsg: confirmMsg,
            onConfirm: onConfirm,
            onCancel: onCancel,
            filteredMessages: filteredMessages,
            llmCharacters: llmCharacters,
            newChar: newChar,
            editingChar: editingChar,
            editingRoomInfo: editingRoomInfo,
            roomInfoDraft: roomInfoDraft,
            editingScene: editingScene,
            sceneDraft: sceneDraft,
            sceneTagsRaw: sceneTagsRaw,
            newDoc: newDoc,
            ragQuery: ragQuery,
            loadMessages: loadMessages,
            loadMoreMessages: loadMoreMessages,
            canManageMessage: canManageMessage,
            startEditingMessage: startEditingMessage,
            cancelEditingMessage: cancelEditingMessage,
            saveMessageEdit: saveMessageEdit,
            deleteMessage: deleteMessage,
            formatEditedAt: formatEditedAt,
            loadMetrics: loadMetrics,
            setStatus: setStatus,
            searchDocs: searchDocs,
            clearDocSearch: clearDocSearch,
            sendMessage: sendMessage,
            exportRoom: exportRoom,
            clearMessages: clearMessages,
            runSwarm: runSwarm,
            addCharacter: addCharacter,
            saveCharacter: saveCharacter,
            deleteCharacter: deleteCharacter,
            addDoc: addDoc,
            deleteDoc: deleteDoc,
            startEdit: startEdit,
            saveRoomInfo: saveRoomInfo,
            startEditRoomInfo: startEditRoomInfo,
            saveScene: saveScene,
            startEditScene: startEditScene,
        };
    },
    props: {
        id: { type: String, required: true },
    },
});
export default (await import('vue')).defineComponent({
    setup() {
        return {};
    },
    props: {
        id: { type: String, required: true },
    },
});
; /* PartiallyEnd: #4569/main.vue */

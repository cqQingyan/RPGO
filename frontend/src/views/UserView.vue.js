import { ref, computed, shallowRef } from 'vue';
import { useRouter } from 'vue-router';
import { requestJSON } from '@/lib/api';
import { clearSession, currentUser, refreshCurrentUser } from '@/lib/session';
import { toastSuccess, toastError } from '@/lib/toast';
import ConfirmModal from '@/components/ConfirmModal.vue';
const router = useRouter();
const roomName = ref('');
const roomSetting = ref('');
const roomSummary = ref('');
const roomTags = ref('');
const loadError = ref('');
const createResult = ref(null);
const rooms = shallowRef([]);
const stats = ref(null);
const searchQuery = ref('');
const tagFilter = ref('');
const roomSearchRows = computed(() => rooms.value.map(room => ({
    room,
    searchText: [room.name, room.setting ?? '', ...(room.tags ?? [])].join('\u0000').toLowerCase(),
    tagsLower: new Set((room.tags ?? []).map(tag => tag.toLowerCase())),
})));
const filteredRooms = computed(() => {
    const q = searchQuery.value.trim().toLowerCase();
    const t = tagFilter.value.trim().toLowerCase();
    if (!q && !t)
        return rooms.value;
    return roomSearchRows.value
        .filter(({ searchText, tagsLower }) => {
        if (q && !searchText.includes(q))
            return false;
        if (t && !tagsLower.has(t))
            return false;
        return true;
    })
        .map(({ room }) => room);
});
const allTags = computed(() => {
    const set = new Set();
    rooms.value.forEach(r => (r.tags ?? []).forEach(t => set.add(t)));
    return [...set].sort();
});
async function refreshRooms() {
    try {
        rooms.value = await requestJSON('/api/user/rooms');
        loadError.value = '';
    }
    catch (error) {
        loadError.value = error instanceof Error ? error.message : '读取房间失败';
    }
}
async function refreshStats() {
    stats.value = await requestJSON('/api/stats');
}
async function createRoom() {
    try {
        const created = await requestJSON('/api/user/rooms', {
            method: 'POST',
            body: JSON.stringify({
                name: roomName.value,
                setting: roomSetting.value,
                summary: roomSummary.value,
                tags: roomTags.value.split(',').map(t => t.trim()).filter(Boolean),
                max_characters: 12,
            }),
        });
        roomName.value = '';
        roomSetting.value = '';
        roomSummary.value = '';
        roomTags.value = '';
        toastSuccess('房间已创建');
        rooms.value = [created, ...rooms.value];
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '创建失败');
    }
}
const cloneNameMap = ref({});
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
async function cloneRoom(roomId) {
    const name = (cloneNameMap.value[roomId] ?? '').trim();
    if (!name) {
        toastError('请先填写克隆后的房间名');
        return;
    }
    try {
        const cloned = await requestJSON(`/api/user/rooms/${roomId}/clone`, {
            method: 'POST',
            body: JSON.stringify({ name }),
        });
        cloneNameMap.value[roomId] = '';
        toastSuccess('克隆成功');
        rooms.value = [cloned, ...rooms.value];
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '克隆失败');
    }
}
async function simulateRoom(roomId) {
    try {
        const updated = await requestJSON(`/api/user/rooms/${roomId}/simulate`, { method: 'POST' });
        rooms.value = rooms.value.map(room => room.id === roomId ? updated : room);
        const s = updated.social;
        toastSuccess(`Tick ${s.tick} | 和谐 ${s.harmony} 紧张 ${s.tension}${s.dominant_topic ? ' | ' + s.dominant_topic : ''}`);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '模拟失败');
    }
}
async function deleteRoom(roomId) {
    if (!await showConfirm('确认删除该房间？此操作不可恢复。'))
        return;
    try {
        await requestJSON(`/api/user/rooms/${roomId}`, { method: 'DELETE' });
        toastSuccess('房间已删除');
        rooms.value = rooms.value.filter(room => room.id !== roomId);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
function enterRoom(roomId) {
    router.push(`/room/${roomId}`);
}
const profileDisplayName = ref('');
const profileCurrentPwd = ref('');
const profileNewPwd = ref('');
const deletePwd = ref('');
async function updateProfile() {
    try {
        const updated = await requestJSON('/api/auth/me', {
            method: 'PATCH',
            body: JSON.stringify({ display_name: profileDisplayName.value }),
        });
        await refreshCurrentUser();
        profileDisplayName.value = updated.display_name;
        toastSuccess('显示名已更新');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '更新失败');
    }
}
async function changePassword() {
    if (!profileCurrentPwd.value || !profileNewPwd.value) {
        toastError('请填写当前密码和新密码');
        return;
    }
    try {
        await requestJSON('/api/auth/password', {
            method: 'POST',
            body: JSON.stringify({ current_password: profileCurrentPwd.value, new_password: profileNewPwd.value }),
        });
        toastSuccess('密码已修改，请重新登录');
        clearSession();
        router.push('/');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '修改失败');
    }
}
async function deleteAccount() {
    if (!await showConfirm('确认删除当前账号？此操作不可恢复。'))
        return;
    try {
        await requestJSON('/api/auth/me', {
            method: 'DELETE',
            body: JSON.stringify({ password: deletePwd.value }),
        });
        clearSession();
        router.push('/');
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
refreshRooms().catch(() => { });
refreshStats().catch(() => { });
if (currentUser.value)
    profileDisplayName.value = currentUser.value.display_name;
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "grid" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-7 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
    ...{ class: "muted" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "grid" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "span-6 card stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "清晨的图书馆",
});
(__VLS_ctx.roomName);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "现代都市",
});
(__VLS_ctx.roomSetting);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
    value: (__VLS_ctx.roomSummary),
    placeholder: "说明这个房间的设定、氛围、规则",
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "奇幻,军事,恐怖",
});
(__VLS_ctx.roomTags);
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.createRoom) },
    ...{ class: "primary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "span-6 card stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "row" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "tag" },
});
(__VLS_ctx.currentUser?.username ?? '未登录');
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "tag" },
});
(__VLS_ctx.currentUser?.role ?? '-');
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({});
(__VLS_ctx.stats ?? '未加载统计');
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "row" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.refreshRooms) },
    ...{ class: "secondary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.refreshStats) },
    ...{ class: "secondary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-5 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "搜索房间名称 / 场景…",
});
(__VLS_ctx.searchQuery);
if (__VLS_ctx.allTags.length) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
        ...{ class: "field" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
        value: (__VLS_ctx.tagFilter),
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "",
    });
    for (const [t] of __VLS_getVForSourceType((__VLS_ctx.allTags))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
            key: (t),
            value: (t),
        });
        (t);
    }
}
if (__VLS_ctx.loadError) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
        ...{ class: "small" },
    });
    (__VLS_ctx.loadError);
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "list" },
});
for (const [room] of __VLS_getVForSourceType((__VLS_ctx.filteredRooms))) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        key: (room.id),
        ...{ class: "item" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "tag" },
        ...{ class: ('status-' + (room.status || 'active')) },
        ...{ style: {} },
    });
    (room.status || 'active');
    for (const [t] of __VLS_getVForSourceType(((room.tags ?? [])))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
            ...{ onClick: (...[$event]) => {
                    __VLS_ctx.tagFilter = t;
                } },
            key: (t),
            ...{ class: "tag" },
            ...{ style: {} },
        });
        (t);
    }
    __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
    (room.name);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small" },
    });
    (room.setting || '未设置场景');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (room.summary || '无摘要');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small" },
    });
    (room.characters?.length ?? 0);
    (room.max_characters);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "stack" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.enterRoom(room.id);
            } },
        ...{ class: "primary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        placeholder: "克隆名",
    });
    (__VLS_ctx.cloneNameMap[room.id]);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.cloneRoom(room.id);
            } },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.simulateRoom(room.id);
            } },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.deleteRoom(room.id);
            } },
        ...{ class: "danger" },
    });
}
if (!__VLS_ctx.filteredRooms.length) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (__VLS_ctx.searchQuery ? '没有匹配的房间' : '暂无房间，先创建一个吧');
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-12" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "grid" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "span-4 card stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "更友好的名字",
});
(__VLS_ctx.profileDisplayName);
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.updateProfile) },
    ...{ class: "primary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "span-4 card stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    type: "password",
});
(__VLS_ctx.profileCurrentPwd);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    type: "password",
});
(__VLS_ctx.profileNewPwd);
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.changePassword) },
    ...{ class: "secondary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "span-4 card stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    type: "password",
});
(__VLS_ctx.deletePwd);
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.deleteAccount) },
    ...{ class: "danger" },
});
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
/** @type {__VLS_StyleScopedClasses['grid']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-7']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['grid']} */ ;
/** @type {__VLS_StyleScopedClasses['span-6']} */ ;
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
/** @type {__VLS_StyleScopedClasses['span-6']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-5']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['list']} */ ;
/** @type {__VLS_StyleScopedClasses['item']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['tag']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-12']} */ ;
/** @type {__VLS_StyleScopedClasses['grid']} */ ;
/** @type {__VLS_StyleScopedClasses['span-4']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['span-4']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['span-4']} */ ;
/** @type {__VLS_StyleScopedClasses['card']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            currentUser: currentUser,
            ConfirmModal: ConfirmModal,
            roomName: roomName,
            roomSetting: roomSetting,
            roomSummary: roomSummary,
            roomTags: roomTags,
            loadError: loadError,
            stats: stats,
            searchQuery: searchQuery,
            tagFilter: tagFilter,
            filteredRooms: filteredRooms,
            allTags: allTags,
            refreshRooms: refreshRooms,
            refreshStats: refreshStats,
            createRoom: createRoom,
            cloneNameMap: cloneNameMap,
            confirmVisible: confirmVisible,
            confirmMsg: confirmMsg,
            onConfirm: onConfirm,
            onCancel: onCancel,
            cloneRoom: cloneRoom,
            simulateRoom: simulateRoom,
            deleteRoom: deleteRoom,
            enterRoom: enterRoom,
            profileDisplayName: profileDisplayName,
            profileCurrentPwd: profileCurrentPwd,
            profileNewPwd: profileNewPwd,
            deletePwd: deletePwd,
            updateProfile: updateProfile,
            changePassword: changePassword,
            deleteAccount: deleteAccount,
        };
    },
});
export default (await import('vue')).defineComponent({
    setup() {
        return {};
    },
});
; /* PartiallyEnd: #4569/main.vue */

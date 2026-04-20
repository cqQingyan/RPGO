import { ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { requestAdminJSON } from '@/lib/api';
import { toastSuccess, toastError } from '@/lib/toast';
import ConfirmModal from '@/components/ConfirmModal.vue';
const router = useRouter();
const adminKey = ref(localStorage.getItem('rpbackend.adminKey') ?? '');
const users = shallowRef([]);
const seedResult = ref(null);
const userResult = ref(null);
const error = ref('');
watch(adminKey, value => {
    const trimmed = value.trim();
    if (trimmed) {
        localStorage.setItem('rpbackend.adminKey', value);
    }
    else {
        localStorage.removeItem('rpbackend.adminKey');
    }
}, { immediate: true });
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
async function refreshUsers() {
    try {
        users.value = await requestAdminJSON('/api/admin/users', adminKey.value);
        error.value = '';
    }
    catch (err) {
        error.value = err instanceof Error ? err.message : '加载用户失败';
    }
}
const rooms = shallowRef([]);
const roomError = ref('');
async function refreshRooms() {
    try {
        rooms.value = await requestAdminJSON('/api/admin/rooms', adminKey.value);
        roomError.value = '';
    }
    catch (err) {
        roomError.value = err instanceof Error ? err.message : '加载失败';
    }
}
const importJson = ref('');
const importResult = ref(null);
async function importRoom() {
    if (!importJson.value.trim())
        return;
    try {
        const parsed = JSON.parse(importJson.value);
        const result = await requestAdminJSON('/api/admin/rooms/import', adminKey.value, {
            method: 'POST',
            body: JSON.stringify(parsed),
        });
        importResult.value = result;
        toastSuccess('导入成功');
        importJson.value = '';
        if (result.room) {
            rooms.value = [result.room, ...rooms.value.filter(room => room.id !== result.room?.id)];
        }
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '导入失败');
    }
}
async function deleteRoom(roomId) {
    if (!await showConfirm(`确认删除房间 ${roomId} ?`))
        return;
    try {
        await requestAdminJSON(`/api/admin/rooms/${roomId}`, adminKey.value, { method: 'DELETE' });
        toastSuccess('房间已删除');
        rooms.value = rooms.value.filter(room => room.id !== roomId);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
async function seedDemo() {
    const seeded = await requestAdminJSON('/api/admin/demo/seed', adminKey.value, {
        method: 'POST',
        body: JSON.stringify({ name: '演示房间' }),
    });
    seedResult.value = seeded;
    rooms.value = [seeded, ...rooms.value.filter(room => room.id !== seeded.id)];
}
const resetPwdMap = ref({});
const roleMap = ref({});
const newUser = ref({ username: '', password: '', display_name: '', role: 'user' });
async function createUser() {
    if (!newUser.value.username || !newUser.value.password) {
        toastError('请填写用户名和密码');
        return;
    }
    try {
        const created = await requestAdminJSON('/api/admin/users', adminKey.value, {
            method: 'POST',
            body: JSON.stringify(newUser.value),
        });
        toastSuccess('用户已创建');
        newUser.value = { username: '', password: '', display_name: '', role: 'user' };
        users.value = [...users.value, created];
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '创建失败');
    }
}
async function changeRole(userId) {
    const role = (roleMap.value[userId] ?? '').trim();
    if (!role) {
        toastError('请先选择新角色');
        return;
    }
    try {
        const updated = await requestAdminJSON(`/api/admin/users/${userId}`, adminKey.value, {
            method: 'PATCH',
            body: JSON.stringify({ role }),
        });
        toastSuccess('角色已更新');
        roleMap.value[userId] = '';
        users.value = users.value.map(u => u.id === userId ? updated : u);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '更新失败');
    }
}
async function deleteUser(userId) {
    if (!await showConfirm(`确认删除用户 ${userId} ?`))
        return;
    try {
        userResult.value = await requestAdminJSON(`/api/admin/users/${userId}`, adminKey.value, { method: 'DELETE' });
        toastSuccess('用户已删除');
        users.value = users.value.filter(user => user.id !== userId);
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '删除失败');
    }
}
async function resetPassword(userId) {
    const password = (resetPwdMap.value[userId] ?? '').trim();
    if (!password) {
        toastError('请先填写新密码');
        return;
    }
    try {
        userResult.value = await requestAdminJSON(`/api/admin/users/${userId}/password`, adminKey.value, {
            method: 'POST',
            body: JSON.stringify({ password }),
        });
        toastSuccess('密码已重置');
        resetPwdMap.value[userId] = '';
    }
    catch (e) {
        toastError(e instanceof Error ? e.message : '重置失败');
    }
}
refreshUsers().catch(() => { });
refreshRooms().catch(() => { });
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "grid" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-5 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
    ...{ class: "muted" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "输入管理员密钥",
});
(__VLS_ctx.adminKey);
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "row" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.refreshUsers) },
    ...{ class: "primary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.seedDemo) },
    ...{ class: "secondary" },
});
if (__VLS_ctx.error) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
        ...{ class: "small" },
    });
    (__VLS_ctx.error);
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({});
(__VLS_ctx.seedResult ?? '尚未执行');
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-7 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "row" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.refreshRooms) },
    ...{ class: "secondary" },
});
if (__VLS_ctx.roomError) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
        ...{ class: "small" },
    });
    (__VLS_ctx.roomError);
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "list" },
});
for (const [room] of __VLS_getVForSourceType((__VLS_ctx.rooms))) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        key: (room.id),
        ...{ class: "item" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
    (room.name);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small" },
    });
    (room.setting || '—');
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (room.id);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.deleteRoom(room.id);
            } },
        ...{ class: "danger" },
    });
}
if (!__VLS_ctx.rooms.length) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-7 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({
    ...{ class: "small muted" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.textarea, __VLS_intrinsicElements.textarea)({
    value: (__VLS_ctx.importJson),
    rows: "5",
    placeholder: '{ "room": {...}, "messages": [...], "docs": [...] }',
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.importRoom) },
    ...{ class: "primary" },
});
if (__VLS_ctx.importResult) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({});
    (__VLS_ctx.importResult);
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-5 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "new_user",
});
(__VLS_ctx.newUser.username);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    type: "password",
    placeholder: "******",
});
(__VLS_ctx.newUser.password);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    placeholder: "New User",
});
(__VLS_ctx.newUser.display_name);
__VLS_asFunctionalElement(__VLS_intrinsicElements.label, __VLS_intrinsicElements.label)({
    ...{ class: "field" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "small" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
    value: (__VLS_ctx.newUser.role),
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
    value: "user",
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
    value: "admin",
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
    ...{ onClick: (__VLS_ctx.createUser) },
    ...{ class: "primary" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "panel span-7 stack" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h2, __VLS_intrinsicElements.h2)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "list" },
});
for (const [user] of __VLS_getVForSourceType((__VLS_ctx.users))) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        key: (user.id),
        ...{ class: "item" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
    __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
    (user.display_name);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small" },
    });
    (user.username);
    (user.role);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "small muted" },
    });
    (user.id);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "stack" },
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "row" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.select, __VLS_intrinsicElements.select)({
        value: (__VLS_ctx.roleMap[user.id]),
        ...{ style: {} },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "user",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.option, __VLS_intrinsicElements.option)({
        value: "admin",
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.changeRole(user.id);
            } },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
        placeholder: "新密码",
        type: "password",
    });
    (__VLS_ctx.resetPwdMap[user.id]);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.resetPassword(user.id);
            } },
        ...{ class: "secondary" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.deleteUser(user.id);
            } },
        ...{ class: "danger" },
    });
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.h3, __VLS_intrinsicElements.h3)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({});
(__VLS_ctx.userResult ?? '暂无操作');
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
/** @type {__VLS_StyleScopedClasses['span-5']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-7']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['list']} */ ;
/** @type {__VLS_StyleScopedClasses['item']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-7']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['field']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['primary']} */ ;
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-5']} */ ;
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
/** @type {__VLS_StyleScopedClasses['panel']} */ ;
/** @type {__VLS_StyleScopedClasses['span-7']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['list']} */ ;
/** @type {__VLS_StyleScopedClasses['item']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['small']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['stack']} */ ;
/** @type {__VLS_StyleScopedClasses['row']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['secondary']} */ ;
/** @type {__VLS_StyleScopedClasses['danger']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            ConfirmModal: ConfirmModal,
            adminKey: adminKey,
            users: users,
            seedResult: seedResult,
            userResult: userResult,
            error: error,
            confirmVisible: confirmVisible,
            confirmMsg: confirmMsg,
            onConfirm: onConfirm,
            onCancel: onCancel,
            refreshUsers: refreshUsers,
            rooms: rooms,
            roomError: roomError,
            refreshRooms: refreshRooms,
            importJson: importJson,
            importResult: importResult,
            importRoom: importRoom,
            deleteRoom: deleteRoom,
            seedDemo: seedDemo,
            resetPwdMap: resetPwdMap,
            roleMap: roleMap,
            newUser: newUser,
            createUser: createUser,
            changeRole: changeRole,
            deleteUser: deleteUser,
            resetPassword: resetPassword,
        };
    },
});
export default (await import('vue')).defineComponent({
    setup() {
        return {};
    },
});
; /* PartiallyEnd: #4569/main.vue */

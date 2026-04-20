import { reactive } from 'vue';
let _id = 0;
export const toasts = reactive([]);
export function toast(message, type = 'info', duration = 3000) {
    const id = ++_id;
    toasts.push({ id, message, type });
    setTimeout(() => {
        const idx = toasts.findIndex(t => t.id === id);
        if (idx !== -1)
            toasts.splice(idx, 1);
    }, duration);
}
export function toastSuccess(msg) { toast(msg, 'success'); }
export function toastError(msg) { toast(msg, 'error', 5000); }

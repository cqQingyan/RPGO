import { reactive } from 'vue'

export type ToastType = 'info' | 'success' | 'error'

export interface Toast {
  id: number
  message: string
  type: ToastType
}

let _id = 0
export const toasts = reactive<Toast[]>([])

export function toast(message: string, type: ToastType = 'info', duration = 3000) {
  const id = ++_id
  toasts.push({ id, message, type })
  setTimeout(() => {
    const idx = toasts.findIndex(t => t.id === id)
    if (idx !== -1) toasts.splice(idx, 1)
  }, duration)
}

export function toastSuccess(msg: string) { toast(msg, 'success') }
export function toastError(msg: string) { toast(msg, 'error', 5000) }

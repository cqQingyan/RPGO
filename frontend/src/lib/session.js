import { computed, ref } from 'vue';
import { requestJSON } from './api';
const tokenKey = 'rpbackend.session';
const initialToken = localStorage.getItem(tokenKey)?.trim() ?? '';
export const sessionToken = ref(initialToken);
export const currentUser = ref(null);
export const isAuthenticated = computed(() => Boolean(sessionToken.value));
export const isAdmin = computed(() => currentUser.value?.role === 'admin');
export function setSessionToken(token) {
    const value = token.trim();
    sessionToken.value = value;
    if (value) {
        localStorage.setItem(tokenKey, value);
    }
    else {
        localStorage.removeItem(tokenKey);
    }
}
export function clearSession() {
    setSessionToken('');
    currentUser.value = null;
}
export async function refreshCurrentUser() {
    if (!sessionToken.value) {
        currentUser.value = null;
        return null;
    }
    try {
        const user = await requestJSON('/api/auth/whoami');
        currentUser.value = user;
        return user;
    }
    catch {
        clearSession();
        return null;
    }
}

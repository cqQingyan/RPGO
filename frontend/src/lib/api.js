export function getTokenHeader() {
    const token = localStorage.getItem('rpbackend.session')?.trim() ?? '';
    return token ? { 'X-Session-Token': token } : {};
}
function buildRequestHeaders(init = {}, auth = {}) {
    const headers = new Headers(init.headers ?? {});
    if (!headers.has('Content-Type') && init.body !== undefined) {
        headers.set('Content-Type', 'application/json');
    }
    if (auth.includeSessionToken !== false) {
        Object.entries(getTokenHeader()).forEach(([key, value]) => headers.set(key, value));
    }
    const trimmedAdminKey = auth.adminKey?.trim() ?? '';
    if (trimmedAdminKey) {
        headers.set('X-API-Key', trimmedAdminKey);
    }
    return headers;
}
export async function requestResponse(path, init = {}, auth = {}) {
    return fetch(path, { ...init, headers: buildRequestHeaders(init, auth) });
}
async function parseJSONResponse(response) {
    const text = await response.text();
    const data = text ? JSON.parse(text) : null;
    if (!response.ok) {
        throw new Error(data?.error ?? `HTTP ${response.status}`);
    }
    return data;
}
export async function requestJSON(path, init = {}) {
    return parseJSONResponse(await requestResponse(path, init));
}
export async function requestAdminJSON(path, adminKey, init = {}) {
    return parseJSONResponse(await requestResponse(path, init, { adminKey }));
}

export interface UserAccount {
  id: string
  username: string
  display_name: string
  role: 'user' | 'admin'
  created_at: string
  updated_at: string
}

export interface Character {
  id: string
  name: string
  role: 'user' | 'assistant' | 'npc' | 'system'
  persona: string
  memory: string
  model: string
  system_prompt: string
  llm_api_key: string
  is_llm: boolean
  created_at: string
  updated_at: string
}

export interface Message {
  id: string
  room_id: string
  author_id: string
  author_name: string
  role: 'user' | 'assistant' | 'system' | 'npc'
  content: string
  edited_at?: string
  created_at: string
}

export interface KnowledgeDocument {
  id: string
  room_id: string
  title: string
  content: string
  source: string
  tags: string[]
  chunk_count?: number
  match_snippet?: string
  search_score?: number
  created_at: string
  updated_at: string
}

export interface SceneState {
  location: string
  mood: string
  time_of_day: string
  tags: string[]
  tension: number
}

export interface SocialState {
  harmony: number
  tension: number
  dominant_topic: string
  last_event: string
  tick: number
}

export interface Room {
  id: string
  name: string
  setting: string
  summary: string
  status: string
  tags: string[]
  max_characters: number
  created_by: string
  characters: Character[]
  scene: SceneState
  social: SocialState
  created_at: string
  updated_at: string
}

export interface RoomMetrics {
  room_id: string
  status: string
  character_count: number
  llm_count: number
  social: { harmony: number; tension: number; tick: number; dominant_topic: string; last_event: string }
  scene: { location: string; mood: string; time_of_day: string; tension: number }
  updated_at: string
}

export interface Stats {
  rooms: number
  messages: number
  documents: number
  characters: number
}

export interface ApiErrorPayload {
  error?: string
}

type RequestAuthOptions = {
  adminKey?: string
  includeSessionToken?: boolean
}

export function getTokenHeader() {
  const token = localStorage.getItem('rpbackend.session')?.trim() ?? ''
  return token ? { 'X-Session-Token': token } : {}
}

function buildRequestHeaders(init: RequestInit = {}, auth: RequestAuthOptions = {}) {
  const headers = new Headers(init.headers ?? {})
  if (!headers.has('Content-Type') && init.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  if (auth.includeSessionToken !== false) {
    Object.entries(getTokenHeader()).forEach(([key, value]) => headers.set(key, value))
  }
  const trimmedAdminKey = auth.adminKey?.trim() ?? ''
  if (trimmedAdminKey) {
    headers.set('X-API-Key', trimmedAdminKey)
  }
  return headers
}

export async function requestResponse(path: string, init: RequestInit = {}, auth: RequestAuthOptions = {}): Promise<Response> {
  return fetch(path, { ...init, headers: buildRequestHeaders(init, auth) })
}

async function parseJSONResponse<T>(response: Response): Promise<T> {
  const text = await response.text()
  const data = text ? JSON.parse(text) : null
  if (!response.ok) {
    throw new Error((data as ApiErrorPayload | null)?.error ?? `HTTP ${response.status}`)
  }
  return data as T
}

export async function requestJSON<T>(path: string, init: RequestInit = {}): Promise<T> {
  return parseJSONResponse<T>(await requestResponse(path, init))
}

export async function requestAdminJSON<T>(path: string, adminKey: string, init: RequestInit = {}): Promise<T> {
  return parseJSONResponse<T>(await requestResponse(path, init, { adminKey }))
}

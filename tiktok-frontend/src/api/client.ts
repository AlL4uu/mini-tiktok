import type { ApiResponse } from '../types/api'
import { clearAuth, getToken } from '../lib/storage'
import { toast } from '../lib/toast'

export class ApiError extends Error {
  code: number

  constructor(code: number, msg: string) {
    super(msg)
    this.code = code
  }
}

type RequestOptions = {
  method?: string
  body?: unknown
  formData?: FormData
  auth?: 'none' | 'optional' | 'required'
  query?: Record<string, string | number | undefined | null>
}

function buildUrl(path: string, query?: RequestOptions['query']) {
  const url = new URL(path, window.location.origin)
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue
      url.searchParams.set(key, String(value))
    }
  }
  return url.pathname + url.search
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, formData, auth = 'optional', query } = options
  const headers: Record<string, string> = {}
  const token = getToken()

  if (auth === 'required' && !token) {
    throw new ApiError(40101, '请先登录')
  }
  if (token && auth !== 'none') {
    headers.Authorization = `Bearer ${token}`
  }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }

  const res = await fetch(buildUrl(path, query), {
    method,
    headers,
    body: formData ?? (body !== undefined ? JSON.stringify(body) : undefined),
  })

  let payload: ApiResponse<T>
  try {
    payload = (await res.json()) as ApiResponse<T>
  } catch {
    throw new ApiError(50001, '服务响应异常')
  }

  if (payload.code !== 0) {
    if (payload.code === 40101) {
      clearAuth()
    }
    throw new ApiError(payload.code, payload.msg || '请求失败')
  }

  return payload.data
}

export function handleApiError(err: unknown, onUnauthorized?: () => void) {
  if (err instanceof ApiError) {
    if (err.code === 40101) {
      onUnauthorized?.()
      return
    }
    toast(err.message)
    return
  }
  toast('网络异常，请稍后重试')
}

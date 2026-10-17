/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import type { ApiResponse } from '@/features/profile/types'
import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

export interface PromptSession {
  id: number
  session_id: string
  client_session_id?: string
  user_id: number
  token_id: number
  username: string
  model_name: string
  source: string
  title: string
  request_count: number
  user_turn_count: number
  input_tokens: number
  output_tokens: number
  status: string
  started_at: number
  ended_at: number
  created_at: number
  updated_at: number
}

export interface PromptRequest {
  id: number
  session_id: number
  request_id: string
  username: string
  endpoint: string
  model_name: string
  method: string
  raw_body: string
  raw_body_truncated: boolean
  prompt_summary: string
  new_prompt_summary: string
  user_turn_count: number
  new_user_turn_count: number
  input_tokens: number
  output_tokens: number
  status: string
  created_at: number
}

export interface PromptSessionQuery {
  p: number
  page_size: number
  search?: string
  model_name?: string
  username?: string
}

export interface PromptSessionPage {
  items: PromptSession[]
  total: number
}

function requireData<T>(response: ApiResponse<T>): T {
  if (!response.success || response.data === undefined) {
    throw createServerError(response)
  }
  return response.data
}

export async function getPromptHistoryConfig(): Promise<{ enabled: boolean }> {
  const response = await api.get<ApiResponse<{ enabled: boolean }>>(
    '/api/prompt-history/config'
  )
  return requireData(response.data)
}

export async function updatePromptHistoryConfig(
  enabled: boolean
): Promise<{ enabled: boolean }> {
  const response = await api.patch<ApiResponse<{ enabled: boolean }>>(
    '/api/prompt-history/config',
    { enabled }
  )
  return requireData(response.data)
}

export async function getPromptSessions(
  params: PromptSessionQuery
): Promise<PromptSessionPage> {
  const response = await api.get<ApiResponse<PromptSessionPage>>(
    '/api/prompt-history/sessions',
    { params }
  )
  return requireData(response.data)
}

export async function getPromptSession(
  id: number
): Promise<{ session: PromptSession; requests: PromptRequest[] }> {
  const response = await api.get<
    ApiResponse<{ session: PromptSession; requests: PromptRequest[] }>
  >(`/api/prompt-history/sessions/${id}`)
  return requireData(response.data)
}

export async function getPromptRequest(
  id: number
): Promise<{ request: PromptRequest }> {
  const response = await api.get<ApiResponse<{ request: PromptRequest }>>(
    `/api/prompt-history/requests/${id}`
  )
  return requireData(response.data)
}

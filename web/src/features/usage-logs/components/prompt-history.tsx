/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'

type PromptConfig = { enabled: boolean }
type PromptSession = {
  id: number
  session_id: string
  client_session_id?: string
  title: string
  model_name: string
  username: string
  request_count: number
  user_turn_count: number
  started_at: number
  ended_at: number
  source: string
}
type PromptRequest = {
  id: number
  endpoint: string
  model_name: string
  prompt_summary: string
  new_prompt_summary: string
  new_user_turn_count: number
  raw_body: string
  created_at: number
  status: string
}

function readData<T>(response: { data?: { data?: T } }): T {
  return response.data?.data as T
}

export function PromptHistory() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const [expanded, setExpanded] = useState<number | null>(null)
  const [requestDetail, setRequestDetail] = useState<number | null>(null)
  const configQuery = useQuery({
    queryKey: ['prompt-history', 'config'],
    queryFn: async () => readData<PromptConfig>((await api.get('/api/prompt-history/config'))),
  })
  const sessionsQuery = useQuery({
    queryKey: ['prompt-history', 'sessions', search],
    queryFn: async () => {
      const response = await api.get('/api/prompt-history/sessions', {
        params: { search, p: 1, page_size: 50 },
      })
      return readData<{ items: PromptSession[] }>(response)
    },
  })
  const configMutation = useMutation({
    mutationFn: async (enabled: boolean) =>
      api.patch('/api/prompt-history/config', { enabled }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['prompt-history'] })
    },
  })
  const detailQuery = useQuery({
    queryKey: ['prompt-history', 'session', expanded],
    queryFn: async () => readData<{ session: PromptSession; requests: PromptRequest[] }>(await api.get(`/api/prompt-history/sessions/${expanded}`)),
    enabled: expanded !== null,
  })
  const requestQuery = useQuery({
    queryKey: ['prompt-history', 'request', requestDetail],
    queryFn: async () =>
      readData<{ request: PromptRequest }>(
        await api.get(`/api/prompt-history/requests/${requestDetail}`)
      ),
    enabled: requestDetail !== null,
  })
  const enabled = configQuery.data?.enabled ?? false
  const sessions = sessionsQuery.data?.items ?? []

  return (
    <div className='flex h-full min-h-0 flex-col gap-4 overflow-auto'>
      <Card>
        <CardHeader className='flex-row items-center justify-between'>
          <CardTitle>{t('Prompt History')}</CardTitle>
          <div className='flex items-center gap-2'>
            <span className='text-muted-foreground text-sm'>{t('Record prompts')}</span>
            <Switch
              checked={enabled}
              disabled={configMutation.isPending}
              onCheckedChange={(value) => configMutation.mutate(value)}
              aria-label={t('Record prompts')}
            />
          </div>
        </CardHeader>
        <CardContent className='space-y-3'>
          <p className='text-muted-foreground text-sm'>
            {t('Capture is off by default. Requests made while it is off are not stored.')}
          </p>
          <Input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t('Search prompt sessions')}
            aria-label={t('Search prompt sessions')}
          />
        </CardContent>
      </Card>
      {sessions.map((session) => (
        <Card key={session.id} size='sm'>
          <CardHeader className='flex-row items-start justify-between'>
            <div>
              <CardTitle>{session.title || t('Inferred session')}</CardTitle>
              <p className='text-muted-foreground text-sm'>
                {session.model_name || t('Unknown model')} · {session.username || t('Unknown user')}
              </p>
            </div>
            <Button variant='outline' size='sm' onClick={() => setExpanded(expanded === session.id ? null : session.id)}>
              {expanded === session.id ? t('Hide') : t('Details')}
            </Button>
          </CardHeader>
          <CardContent className='text-muted-foreground text-sm'>
            <span>{t('{{count}} requests', { count: session.request_count })}</span>
            <span className='mx-2'>·</span>
            <span>{t('{{count}} user turns', { count: session.user_turn_count })}</span>
            {expanded === session.id && detailQuery.data?.requests.map((request) => (
              <div key={request.id} className='mt-3 rounded-md border p-3'>
                {request.new_prompt_summary && (
                  <div className='font-medium'>{request.new_prompt_summary}</div>
                )}
                {!request.new_prompt_summary && request.new_user_turn_count === 0 && (
                  <div className='text-muted-foreground'>{t('No new user prompt')}</div>
                )}
                <div className='mt-1 text-xs'>{request.endpoint} · {request.model_name} · {request.status}</div>
                <Button
                  variant='link'
                  size='sm'
                  className='mt-1 h-auto px-0'
                  onClick={() => setRequestDetail(requestDetail === request.id ? null : request.id)}
                >
                  {requestDetail === request.id ? t('Hide raw JSON') : t('View raw JSON')}
                </Button>
                {requestDetail === request.id && (
                  <pre className='bg-muted mt-2 max-h-48 overflow-auto rounded p-2 text-xs'>
                    {requestQuery.data?.request.raw_body}
                  </pre>
                )}
              </div>
            ))}
          </CardContent>
        </Card>
      ))}
      {!sessionsQuery.isLoading && sessions.length === 0 && (
        <p className='text-muted-foreground p-4 text-center text-sm'>{t('No prompt sessions')}</p>
      )}
    </div>
  )
}

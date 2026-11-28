/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatTimestampToDate } from '@/lib/format'

import { RequestRecordButton } from '../../records/request-record-details'
import { DetailRow, DetailSection } from '../dialogs/log-detail-layout'
import { ModelBadge } from '../model-badge'
import {
  getPromptRequest,
  getPromptSession,
  type PromptRequest,
  type PromptSession,
} from './api'

function formatRawBody(rawBody: string): string {
  try {
    return JSON.stringify(JSON.parse(rawBody), null, 2)
  } catch {
    return rawBody || '-'
  }
}

function PromptRequestRawBody(props: {
  requestId: number
  truncated: boolean
}) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['prompt-history', 'request', props.requestId],
    queryFn: () => getPromptRequest(props.requestId),
  })

  if (query.isPending) {
    return (
      <div className='text-muted-foreground flex items-center gap-2 py-1 text-xs'>
        <Loader2 className='size-3.5 animate-spin' />
        {t('Loading...')}
      </div>
    )
  }

  if (query.isError) {
    return (
      <Alert variant='destructive'>
        <AlertDescription className='flex items-center justify-between gap-2'>
          <span>{t('Failed to load request details')}</span>
          <Button
            size='sm'
            variant='outline'
            onClick={() => void query.refetch()}
          >
            {t('Retry')}
          </Button>
        </AlertDescription>
      </Alert>
    )
  }

  return (
    <div className='space-y-1.5'>
      <pre className='bg-muted/60 max-h-72 overflow-auto rounded-md border p-2 text-[11px] break-all whitespace-pre-wrap'>
        {formatRawBody(query.data.request.raw_body)}
      </pre>
      {props.truncated && (
        <p className='text-muted-foreground text-xs'>
          {t('The request body was truncated.')}
        </p>
      )}
    </div>
  )
}

function PromptRequestItem(props: { request: PromptRequest; userId: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [showRawBody, setShowRawBody] = useState(false)
  const request = props.request
  const failed = request.status === 'failed'
  let promptSummary: React.ReactNode = null
  if (request.new_prompt_summary) {
    promptSummary = (
      <p className='text-sm leading-relaxed break-words'>
        {request.new_prompt_summary}
      </p>
    )
  } else if (request.new_user_turn_count === 0) {
    promptSummary = (
      <p className='text-muted-foreground text-xs'>{t('No new user prompt')}</p>
    )
  }

  return (
    <div className='min-w-0 space-y-1.5 rounded-md border p-2.5'>
      <div className='flex flex-wrap items-center gap-2 text-xs'>
        <span className='font-mono tabular-nums'>
          {formatTimestampToDate(request.created_at)}
        </span>
        <StatusBadge
          label={failed ? t('Failed') : t('Success')}
          variant={failed ? 'danger' : 'success'}
          copyable={false}
        />
        <span className='text-muted-foreground font-mono'>
          {request.endpoint || '-'}
        </span>
        <span className='text-muted-foreground ms-auto font-mono tabular-nums'>
          {formatCompactNumber(request.input_tokens, locale)} /{' '}
          {formatCompactNumber(request.output_tokens, locale)}
        </span>
      </div>
      {promptSummary}
      <Button
        variant='link'
        size='sm'
        className='h-auto px-0'
        aria-expanded={showRawBody}
        onClick={() => setShowRawBody((current) => !current)}
      >
        {showRawBody ? t('Hide raw JSON') : t('View raw JSON')}
      </Button>
      <RequestRecordButton
        requestId={request.request_id}
        userId={props.userId}
        isAdmin
      />
      {showRawBody && (
        <PromptRequestRawBody
          requestId={request.id}
          truncated={request.raw_body_truncated}
        />
      )}
    </div>
  )
}

function PromptSessionRequests(props: { sessionId: number; userId: number }) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['prompt-history', 'session', props.sessionId],
    queryFn: () => getPromptSession(props.sessionId),
  })

  if (query.isPending) {
    return (
      <div className='text-muted-foreground flex items-center gap-2 py-1 text-xs'>
        <Loader2 className='size-3.5 animate-spin' />
        {t('Loading...')}
      </div>
    )
  }

  if (query.isError) {
    return (
      <Alert variant='destructive'>
        <AlertDescription className='flex items-center justify-between gap-2'>
          <span>{t('Failed to load prompt sessions')}</span>
          <Button
            size='sm'
            variant='outline'
            onClick={() => void query.refetch()}
          >
            {t('Retry')}
          </Button>
        </AlertDescription>
      </Alert>
    )
  }

  if (query.data.requests.length === 0) {
    return (
      <p className='text-muted-foreground text-xs'>
        {t('No requests in this session')}
      </p>
    )
  }

  return (
    <div className='space-y-2'>
      {query.data.requests.map((request) => (
        <PromptRequestItem
          key={request.id}
          request={request}
          userId={props.userId}
        />
      ))}
    </div>
  )
}

function PromptSessionDetailsContent(props: { session: PromptSession }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const session = props.session

  return (
    <div className='min-w-0 space-y-3'>
      <div className='min-w-0 space-y-1.5'>
        <p className='text-sm leading-relaxed font-medium break-words'>
          {session.title || t('No user prompt captured')}
        </p>
        <div className='flex flex-wrap items-center gap-2 text-xs'>
          <StatusBadge
            label={session.status === 'failed' ? t('Failed') : t('Success')}
            variant={session.status === 'failed' ? 'danger' : 'success'}
            copyable={false}
          />
          <Badge
            variant='outline'
            className='text-muted-foreground h-4 px-1.5 text-[10px] font-normal'
          >
            {session.source === 'client'
              ? t('Client session')
              : t('Inferred session')}
          </Badge>
          {session.model_name && <ModelBadge modelName={session.model_name} />}
        </div>
      </div>

      <DetailSection label={t('Session')}>
        <DetailRow
          label={t('Started')}
          value={formatTimestampToDate(session.started_at)}
          mono
        />
        <DetailRow
          label={t('Ended')}
          value={formatTimestampToDate(session.ended_at)}
          mono
        />
        <DetailRow
          label={t('User')}
          value={session.username || t('Unknown user')}
        />
        <DetailRow
          label={t('Requests')}
          value={formatCompactNumber(session.request_count, locale)}
        />
        <DetailRow
          label={t('User turns')}
          value={formatCompactNumber(session.user_turn_count, locale)}
        />
        <DetailRow
          label={t('Tokens')}
          value={`${formatCompactNumber(session.input_tokens, locale)} / ${formatCompactNumber(session.output_tokens, locale)}`}
          mono
        />
        <DetailRow label={t('Session ID')} value={session.session_id} mono />
      </DetailSection>

      <DetailSection label={t('Requests')}>
        <PromptSessionRequests
          sessionId={session.id}
          userId={session.user_id}
        />
      </DetailSection>
    </div>
  )
}

export function PromptSessionDetailsDialog(props: { session: PromptSession }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <Dialog
      open={open}
      onOpenChange={setOpen}
      title={t('Prompt session details')}
      description={t('View the requests captured for this session')}
      descriptionClassName='sr-only'
      trigger={
        <Button variant='ghost' size='sm' className='h-7 px-2'>
          {t('Details')}
        </Button>
      }
      contentClassName='min-w-0 sm:max-w-3xl max-sm:max-h-(--dialog-available-height) max-sm:w-[calc(100vw-1.5rem)] max-sm:max-w-[calc(100vw-1.5rem)]'
      titleClassName='text-base'
      contentHeight='auto'
    >
      <PromptSessionDetailsContent session={props.session} />
    </Dialog>
  )
}

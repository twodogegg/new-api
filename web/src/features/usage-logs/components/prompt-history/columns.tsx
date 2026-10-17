/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { TruncatedCell } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatCompactNumber,
  formatNumber,
  formatTimestampToDate,
} from '@/lib/format'

import { formatDurationText } from '../columns/column-helpers'
import { ModelBadge } from '../model-badge'
import type { PromptSession } from './api'
import { PromptSessionDetailsDialog } from './session-details-dialog'

export function usePromptSessionColumns(): ColumnDef<PromptSession>[] {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return useMemo(
    (): ColumnDef<PromptSession>[] => [
      {
        accessorKey: 'started_at',
        header: t('Time'),
        size: 148,
        cell: ({ row }) => {
          const session = row.original
          const durationSeconds =
            session.ended_at > session.started_at
              ? session.ended_at - session.started_at
              : 0
          return (
            <div className='flex min-w-0 flex-col gap-0.5'>
              <span className='truncate font-mono text-xs tabular-nums'>
                {formatTimestampToDate(session.started_at)}
              </span>
              {durationSeconds > 0 && (
                <span className='text-muted-foreground/70 truncate text-[11px] tabular-nums'>
                  {formatDurationText(durationSeconds, t)}
                </span>
              )}
            </div>
          )
        },
        meta: { label: t('Time'), mobileOrder: 3 },
      },
      {
        id: 'title',
        accessorFn: (session) => session.title || session.session_id,
        header: t('Session'),
        size: 360,
        cell: ({ row }) => {
          const session = row.original
          return (
            <div className='min-w-0 space-y-1'>
              <div className='flex min-w-0 items-center gap-2'>
                <TruncatedCell
                  className='font-medium'
                  tooltipContent={session.title || undefined}
                >
                  {session.title || t('No user prompt captured')}
                </TruncatedCell>
                <Badge
                  variant='outline'
                  className='text-muted-foreground h-4 shrink-0 px-1.5 text-[10px] font-normal'
                >
                  {session.source === 'client'
                    ? t('Client session')
                    : t('Inferred session')}
                </Badge>
              </div>
              <TruncatedCell
                className='text-muted-foreground/70 font-mono text-[11px]'
                tooltipContent={session.session_id}
              >
                {session.session_id}
              </TruncatedCell>
            </div>
          )
        },
        meta: { label: t('Session'), mobileTitle: true },
      },
      {
        accessorKey: 'model_name',
        header: t('Model'),
        size: 190,
        cell: ({ row }) =>
          row.original.model_name ? (
            <ModelBadge modelName={row.original.model_name} />
          ) : (
            <span className='text-muted-foreground text-xs'>-</span>
          ),
        meta: { label: t('Model'), mobileOrder: 0 },
      },
      {
        accessorKey: 'username',
        header: t('User'),
        size: 110,
        cell: ({ row }) => (
          <TruncatedCell className='max-w-40 text-xs'>
            {row.original.username || t('Unknown user')}
          </TruncatedCell>
        ),
        meta: { label: t('User'), mobileOrder: 1 },
      },
      {
        accessorKey: 'request_count',
        header: t('Requests'),
        size: 108,
        cell: ({ row }) => {
          const session = row.original
          return (
            <div className='flex min-w-0 flex-col gap-0.5'>
              <span className='text-xs font-medium tabular-nums'>
                {formatNumber(session.request_count, locale)}
              </span>
              <span className='text-muted-foreground/70 truncate text-[11px]'>
                {t('{{count}} user turns', { count: session.user_turn_count })}
              </span>
            </div>
          )
        },
        meta: { label: t('Requests'), mobileOrder: 2 },
      },
      {
        id: 'tokens',
        accessorFn: (session) => session.input_tokens + session.output_tokens,
        header: t('Tokens'),
        size: 108,
        cell: ({ row }) => {
          const session = row.original
          return (
            <TruncatedCell
              className='font-mono text-xs tabular-nums'
              tooltipContent={`${t('Input tokens')}: ${formatNumber(session.input_tokens, locale)} · ${t('Output tokens')}: ${formatNumber(session.output_tokens, locale)}`}
            >
              {formatCompactNumber(session.input_tokens, locale)} /{' '}
              {formatCompactNumber(session.output_tokens, locale)}
            </TruncatedCell>
          )
        },
        meta: { label: t('Tokens'), mobileHidden: true },
      },
      {
        accessorKey: 'status',
        header: t('Status'),
        size: 88,
        cell: ({ row }) => (
          <StatusBadge
            label={
              row.original.status === 'failed' ? t('Failed') : t('Success')
            }
            variant={row.original.status === 'failed' ? 'danger' : 'success'}
            copyable={false}
          />
        ),
        meta: { label: t('Status'), mobileBadge: true },
      },
      {
        id: 'actions',
        header: t('Actions'),
        size: 88,
        cell: ({ row }) => (
          <PromptSessionDetailsDialog session={row.original} />
        ),
        meta: { label: t('Actions') },
      },
    ],
    [locale, t]
  )
}

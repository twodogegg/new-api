/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import { useIsFetching, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, Eye } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { formatLogQuota, formatTimestampToDate } from '@/lib/format'

import { getAllImageLogs, getImageLogDetail, getUserImageLogs } from '../api'
import { CompactDateTimeRangePicker } from './compact-date-time-range-picker'
import {
  LogsFilterField,
  LogsFilterInput,
  LogsFilterToolbar,
} from './logs-filter-toolbar'
import { useLogsViewScope } from './usage-logs-provider'

interface ImageLog {
  id: number
  username?: string
  model_name: string
  operation: string
  prompt: string
  status: string
  quota: number
  use_time: number
  created_at: number
  image_count: number
  reference_image_count: number
}

interface ImageLogDetail extends ImageLog {
  request_id: string
  upstream_request_id: string
  request_body: string
  response_body: string
}

interface ImageLogFilters {
  startTime?: Date
  endTime?: Date
  model: string
  operation: string
  status: string
  prompt: string
  requestId: string
  upstreamRequestId: string
  channel: string
}

function getDefaultTimeRange(): { start: Date; end: Date } {
  const now = new Date()
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  return { start, end: new Date(now.getTime() + 3600 * 1000) }
}

// Images are never shipped inside the log JSON (it may carry megabytes of
// base64); they are fetched per-image from the backend, which decodes stored
// data URLs or redirects to stored http(s) URLs.
function getImageLogImageUrl(id: number, kind: 'output' | 'reference', index: number): string {
  return `/api/image-logs/${id}/images/${kind}/${index}`
}

function JsonPanel(props: { value: string }) {
  try {
    return <pre className='text-xs break-all whitespace-pre-wrap'>{JSON.stringify(JSON.parse(props.value), null, 2)}</pre>
  } catch {
    return <pre className='text-xs break-all whitespace-pre-wrap'>{props.value || '-'}</pre>
  }
}

export function ImageLogs() {
  const { t } = useTranslation()
  const { isAdminView } = useLogsViewScope()
  const queryClient = useQueryClient()
  const fetchingLogs = useIsFetching({ queryKey: ['image-logs'] })
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState<ImageLogDetail | null>(null)
  const [filters, setFilters] = useState<ImageLogFilters>(() => {
    const { start, end } = getDefaultTimeRange()
    return { startTime: start, endTime: end, model: '', operation: '', status: '', prompt: '', requestId: '', upstreamRequestId: '', channel: '' }
  })
  const [appliedFilters, setAppliedFilters] = useState(filters)

  useEffect(() => {
    const { start, end } = getDefaultTimeRange()
    const next = { startTime: start, endTime: end, model: '', operation: '', status: '', prompt: '', requestId: '', upstreamRequestId: '', channel: '' }
    setFilters(next)
    setAppliedFilters(next)
    setPage(1)
  }, [isAdminView])

  const query = useQuery({
    queryKey: ['image-logs', isAdminView, page, appliedFilters],
    queryFn: () => {
      const params = {
        p: page,
        page_size: 20,
        model_name: appliedFilters.model || undefined,
        operation: appliedFilters.operation || undefined,
        status: appliedFilters.status || undefined,
        prompt: appliedFilters.prompt || undefined,
        request_id: appliedFilters.requestId || undefined,
        upstream_request_id: appliedFilters.upstreamRequestId || undefined,
        channel_id: isAdminView ? appliedFilters.channel || undefined : undefined,
        start_timestamp: appliedFilters.startTime ? Math.floor(appliedFilters.startTime.getTime() / 1000) : undefined,
        end_timestamp: appliedFilters.endTime ? Math.floor(appliedFilters.endTime.getTime() / 1000) : undefined,
      }
      return isAdminView ? getAllImageLogs(params) : getUserImageLogs(params)
    },
  })
  const detailQuery = useQuery({
    queryKey: ['image-log', selected?.id],
    queryFn: () => {
      if (selected === null) throw new Error('No image log selected')
      return getImageLogDetail(selected.id)
    },
    enabled: selected !== null,
  })

  const updateFilter = useCallback((field: keyof ImageLogFilters, value: string | Date | undefined) => {
    setFilters((current) => ({ ...current, [field]: value }))
  }, [])
  const handleSearch = useCallback(() => {
    setPage(1)
    setAppliedFilters(filters)
    queryClient.invalidateQueries({ queryKey: ['image-logs'] })
  }, [filters, queryClient])
  const handleReset = useCallback(() => {
    const { start, end } = getDefaultTimeRange()
    const next = { startTime: start, endTime: end, model: '', operation: '', status: '', prompt: '', requestId: '', upstreamRequestId: '', channel: '' }
    setFilters(next)
    setAppliedFilters(next)
    setPage(1)
    queryClient.invalidateQueries({ queryKey: ['image-logs'] })
  }, [queryClient])
  const handleKeyDown = useCallback((event: React.KeyboardEvent) => {
    if (event.key === 'Enter') handleSearch()
  }, [handleSearch])

  const data = query.data?.data
  const logs = data?.items ?? []
  const total = data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / 20))
  const detail = (detailQuery.data?.data ?? selected) as ImageLogDetail | null
  const additionalCount = [filters.model, filters.operation, filters.status, filters.prompt, filters.requestId, filters.upstreamRequestId, filters.channel].filter(Boolean).length
  const dateRangeFilter = <LogsFilterField wide><CompactDateTimeRangePicker start={filters.startTime} end={filters.endTime} onChange={({ start, end }) => { updateFilter('startTime', start); updateFilter('endTime', end) }} /></LogsFilterField>
  const basicFilters = <>
    {dateRangeFilter}
    <LogsFilterField><LogsFilterInput placeholder={t('Filter by model')} value={filters.model} onChange={(event) => updateFilter('model', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
    <LogsFilterField><LogsFilterInput placeholder={t('Filter by prompt')} value={filters.prompt} onChange={(event) => updateFilter('prompt', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
    {isAdminView && <LogsFilterField><LogsFilterInput placeholder={t('Channel ID')} value={filters.channel} onChange={(event) => updateFilter('channel', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>}
  </>
  const advancedFilters = <>
    <LogsFilterField><LogsFilterInput placeholder={t('Operation (generation or edit)')} value={filters.operation} onChange={(event) => updateFilter('operation', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
    <LogsFilterField><LogsFilterInput placeholder={t('Status')} value={filters.status} onChange={(event) => updateFilter('status', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
    <LogsFilterField><LogsFilterInput placeholder={t('Request ID')} value={filters.requestId} onChange={(event) => updateFilter('requestId', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
    <LogsFilterField><LogsFilterInput placeholder={t('Upstream request ID')} value={filters.upstreamRequestId} onChange={(event) => updateFilter('upstreamRequestId', event.target.value)} onKeyDown={handleKeyDown} /></LogsFilterField>
  </>

  return <div className='flex h-full min-h-0 flex-col gap-4'>
    <LogsFilterToolbar primaryFilters={basicFilters} advancedFilters={advancedFilters} mobilePinnedFilters={dateRangeFilter} mobileFilters={<>{basicFilters}{advancedFilters}</>} mobileFilterCount={additionalCount} hasActiveFilters={additionalCount > 0} hasAdvancedActiveFilters={additionalCount > 0} advancedFilterCount={additionalCount} onSearch={handleSearch} searchLoading={fetchingLogs > 0} onReset={handleReset} />
    <div className='min-h-0 flex-1 overflow-auto rounded-md border'>
      <table className='w-full text-left text-sm'><thead className='bg-muted/50 text-muted-foreground sticky top-0 text-xs'><tr><th className='p-3'>{t('Time')}</th>{isAdminView && <th className='p-3'>{t('User')}</th>}<th className='p-3'>{t('Model')}</th><th className='p-3'>{t('Operation')}</th><th className='p-3'>{t('Prompt')}</th><th className='p-3'>{t('Images')}</th><th className='p-3'>{t('Quota')}</th><th className='p-3'>{t('Details')}</th></tr></thead><tbody>
        {logs.map((log) => <tr key={log.id} className='border-t'><td className='p-3 font-mono text-xs'>{formatTimestampToDate(log.created_at, 'seconds')}</td>{isAdminView && <td className='p-3'>{log.username || '-'}</td>}<td className='p-3 font-mono text-xs'>{log.model_name}</td><td className='p-3'>{t(log.operation === 'edit' ? 'Edit' : 'Generation')}</td><td className='max-w-xs truncate p-3' title={log.prompt}>{log.prompt}</td><td className='p-3'>{log.image_count > 0 ? <img src={getImageLogImageUrl(log.id, 'output', 0)} alt={t('Generated image')} className='size-10 rounded object-cover' loading='lazy' decoding='async' /> : '-'}</td><td className='p-3'>{formatLogQuota(log.quota)}</td><td className='p-3'><Button variant='ghost' size='icon-sm' aria-label={t('View details')} onClick={() => setSelected(log as ImageLogDetail)}><Eye /></Button></td></tr>)}
        {!query.isLoading && logs.length === 0 && <tr><td colSpan={isAdminView ? 8 : 7} className='text-muted-foreground p-8 text-center'>{t('No image logs found')}</td></tr>}
      </tbody></table>
    </div>
    <div className='flex items-center justify-end gap-2 text-sm'><span className='text-muted-foreground'>{page} / {totalPages}</span><Button variant='outline' size='icon-sm' disabled={page <= 1} aria-label={t('Previous page')} onClick={() => setPage((current) => current - 1)}><ChevronLeft /></Button><Button variant='outline' size='icon-sm' disabled={page >= totalPages} aria-label={t('Next page')} onClick={() => setPage((current) => current + 1)}><ChevronRight /></Button></div>
    <Dialog open={selected !== null} onOpenChange={(open) => !open && setSelected(null)} title={t('Image log details')} contentClassName='sm:max-w-4xl' bodyClassName='min-h-0 flex-1'><ScrollArea className='max-h-[70vh] pr-3'>{detail && <div className='space-y-5'><div className='grid gap-2 text-sm sm:grid-cols-2'><div><b>{t('Request ID')}:</b> {detail.request_id || '-'}</div><div><b>{t('Upstream request ID')}:</b> {detail.upstream_request_id || '-'}</div></div>{detail.reference_image_count > 0 && <section><h3 className='mb-2 font-medium'>{t('Reference images')}</h3><div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>{Array.from({ length: detail.reference_image_count }, (_, index) => <a key={index} href={getImageLogImageUrl(detail.id, 'reference', index)} target='_blank' rel='noreferrer'><img src={getImageLogImageUrl(detail.id, 'reference', index)} alt={t('Reference image')} className='aspect-square w-full rounded border object-cover' loading='lazy' decoding='async' /></a>)}</div></section>}{detail.image_count > 0 && <section><h3 className='mb-2 font-medium'>{t('Generated images')}</h3><div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>{Array.from({ length: detail.image_count }, (_, index) => <a key={index} href={getImageLogImageUrl(detail.id, 'output', index)} target='_blank' rel='noreferrer'><img src={getImageLogImageUrl(detail.id, 'output', index)} alt={t('Generated image')} className='aspect-square w-full rounded border object-cover' loading='lazy' decoding='async' /></a>)}</div></section>}<section><h3 className='mb-2 font-medium'>{t('Request parameters')}</h3><div className='bg-muted rounded-md p-3'><JsonPanel value={detail.request_body} /></div></section><section><h3 className='mb-2 font-medium'>{t('Upstream response')}</h3><div className='bg-muted rounded-md p-3'><JsonPanel value={detail.response_body} /></div></section></div>}</ScrollArea></Dialog>
  </div>
}

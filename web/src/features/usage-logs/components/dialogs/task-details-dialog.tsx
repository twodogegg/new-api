/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Shield01Icon, Wrench01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Label } from '@/components/ui/label'
import { formatLogQuota, formatTimestampToDate } from '@/lib/format'
import { translateServerText } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { getTaskDetails } from '../../api'
import { taskActionMapper, taskStatusMapper } from '../../lib/mappers'
import { resolveTaskDetailAccess } from '../../lib/task-details'
import { isExternalHttpUrl } from '../../lib/utils'
import { RequestRecordButton } from '../../records/request-record-details'
import type { TaskDetails, TaskLog, TaskRequestSnapshot } from '../../types'
import { PluginAuthorLink } from '../plugin-author-link'

function DetailRow(props: {
  label: React.ReactNode
  value: React.ReactNode
  mono?: boolean
}) {
  return (
    <div className='grid min-w-0 grid-cols-[6rem_minmax(0,1fr)] gap-2 text-sm sm:grid-cols-[8rem_minmax(0,1fr)]'>
      <span className='text-muted-foreground text-xs'>{props.label}</span>
      <span
        className={cn(
          'min-w-0 text-xs break-all sm:wrap-break-word',
          props.mono && 'font-mono'
        )}
      >
        {props.value}
      </span>
    </div>
  )
}

function DetailSection(props: {
  label: string
  icon?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className='min-w-0 space-y-1.5'>
      <Label className='flex items-center gap-1.5 text-xs font-semibold'>
        {props.icon}
        {props.label}
      </Label>
      <div className='bg-muted/30 min-w-0 space-y-1.5 rounded-md border p-2.5'>
        {props.children}
      </div>
    </section>
  )
}

function formatTaskTimestamp(value?: number): string {
  return value ? formatTimestampToDate(value, 'seconds') : '-'
}

function getImageSource(value: string, keyHint = ''): string | null {
  const normalizedKey = keyHint.toLowerCase()
  const isImageKey = normalizedKey.includes('image')
  const isVideoKey = normalizedKey.includes('video')
  const isImageData = value.startsWith('data:image/')
  if (isImageData) return value

  if (isExternalHttpUrl(value)) {
    try {
      const isImagePath = /\.(avif|gif|jpe?g|png|webp)$/i.test(
        new URL(value).pathname
      )
      if (!isVideoKey && (isImageKey || isImagePath)) return value
    } catch {
      return null
    }
  }

  if (
    isImageKey &&
    /^[A-Za-z0-9+/]+={0,2}$/.test(value) &&
    value.length % 4 === 0
  ) {
    try {
      const header = atob(value.slice(0, 16))
      let mimeType = ''
      if (header.startsWith('\x89PNG\r\n\x1a\n')) mimeType = 'image/png'
      if (header.startsWith('\xff\xd8\xff')) mimeType = 'image/jpeg'
      if (header.startsWith('GIF8')) mimeType = 'image/gif'
      if (header.startsWith('RIFF') && header.slice(8, 12) === 'WEBP') {
        mimeType = 'image/webp'
      }
      if (header.slice(4, 12) === 'ftypavif') mimeType = 'image/avif'
      if (mimeType) return `data:${mimeType};base64,${value}`
    } catch {
      return null
    }
  }
  return null
}

function VideoParameters(props: { request: TaskRequestSnapshot }) {
  const { t } = useTranslation()
  const request = props.request
  return (
    <>
      <DetailRow label={t('Model')} value={request.model || '-'} mono />
      <DetailRow label={t('Duration')} value={request.duration || '-'} />
      {request.ratio && (
        <DetailRow label={t('Aspect Ratio')} value={request.ratio} />
      )}
      <DetailRow label={t('Resolution')} value={request.resolution || '-'} />
      <DetailRow label={t('Seed')} value={request.seed ?? '-'} mono />
      {request.guidance_scale != null && (
        <DetailRow label={t('Guidance Scale')} value={request.guidance_scale} />
      )}
      {request.generate_audio != null && (
        <DetailRow
          label={t('Generate Audio')}
          value={request.generate_audio ? t('Enabled') : t('Disabled')}
        />
      )}
      {request.watermark != null && (
        <DetailRow
          label={t('Watermark')}
          value={request.watermark ? t('Enabled') : t('Disabled')}
        />
      )}
      {request.prompt && (
        <DetailRow
          label={t('Prompt')}
          value={
            <div className='flex min-w-0 items-start gap-1'>
              <span className='min-w-0 flex-1 whitespace-pre-wrap'>
                {request.prompt}
              </span>
              <CopyButton
                value={request.prompt}
                size='sm'
                className='h-7 w-7 p-0'
              />
            </div>
          }
        />
      )}
    </>
  )
}

function InputMedia(props: { request: TaskRequestSnapshot }) {
  const { t } = useTranslation()
  const media = props.request.content
    ?.filter((item) => item.type !== 'text' && item.url)
    .map((item) => {
      const url = item.url ?? ''
      return {
        ...item,
        url,
        imageSource: getImageSource(url, item.type),
        isExternalHttpUrl: isExternalHttpUrl(url),
      }
    })
  if (!media?.length) return null
  return (
    <DetailSection label={t('Input Media')}>
      {media.map((item) => (
        <DetailRow
          key={`${item.type}-${item.role}-${item.url}`}
          label={item.role ? `${item.type} · ${item.role}` : item.type}
          value={
            <div className='min-w-0 space-y-2'>
              {item.imageSource && (
                <img
                  src={item.imageSource}
                  alt={item.role || t('Reference image')}
                  className='max-h-40 max-w-full rounded border object-contain'
                />
              )}
              <div className='flex min-w-0 items-center gap-1'>
                {item.isExternalHttpUrl ? (
                  <a
                    href={item.url}
                    target='_blank'
                    rel='noopener noreferrer'
                    className='text-primary min-w-0 flex-1 truncate hover:underline'
                    title={item.url}
                  >
                    {item.url}
                  </a>
                ) : (
                  <span className='min-w-0 flex-1 truncate' title={item.url}>
                    {item.url}
                  </span>
                )}
                <CopyButton
                  value={item.url}
                  size='sm'
                  className='h-7 w-7 p-0'
                />
              </div>
            </div>
          }
          mono
        />
      ))}
    </DetailSection>
  )
}

function renderResponseData(data: unknown): string {
  if (data == null || data === '') return ''
  if (typeof data !== 'string') return JSON.stringify(data, null, 2)
  try {
    return JSON.stringify(JSON.parse(data), null, 2)
  } catch {
    return data
  }
}

interface TaskDetailsDialogProps {
  log: TaskLog
  isAdmin: boolean
  isRoot: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TaskDetailsDialog(props: TaskDetailsDialogProps) {
  const { t } = useTranslation()
  const access = resolveTaskDetailAccess(props.log, props.isAdmin, props.isRoot)
  const plugin = access.plugin
  const runtime = access.runtime
  const properties = props.log.properties
  // Request snapshot / upstream response are only exposed on the admin
  // detail endpoint; skip the query entirely for self views.
  const { data: detailsData } = useQuery({
    queryKey: ['task-details', props.log.id],
    queryFn: () => getTaskDetails(props.log.id),
    enabled: props.open && props.isAdmin,
  })
  const details: TaskDetails | undefined = detailsData?.data
  const request = details?.request
  const responseData = details ? renderResponseData(details.data) : ''

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={
        <span className='flex items-center gap-2'>
          {t('Task Details')}
          <StatusBadge
            label={t(
              taskStatusMapper.getLabel(
                props.log.status,
                props.log.status || 'Submitting'
              )
            )}
            variant={taskStatusMapper.getVariant(props.log.status)}
            size='sm'
            copyable={false}
          />
        </span>
      }
      description={t('View the complete details for this task')}
      contentClassName='min-w-0 overflow-hidden sm:max-w-2xl'
      contentHeight='min(72dvh, 720px)'
      bodyClassName='pr-2 sm:pr-4'
    >
      <div className='space-y-3'>
        <RequestRecordButton
          taskId={props.log.task_id}
          isAdmin={props.isAdmin}
        />
        <DetailSection label={t('Basic Information')}>
          <DetailRow label={t('Task ID')} value={props.log.task_id} mono />
          <DetailRow label={t('Platform')} value={props.log.platform} mono />
          <DetailRow
            label={t('Action')}
            value={t(taskActionMapper.getLabel(props.log.action))}
          />
          <DetailRow
            label={t('Progress')}
            value={props.log.progress || '-'}
            mono
          />
          <DetailRow
            label={t('Submit Time')}
            value={formatTaskTimestamp(props.log.submit_time)}
            mono
          />
          <DetailRow
            label={t('Start Time')}
            value={formatTaskTimestamp(props.log.start_time)}
            mono
          />
          <DetailRow
            label={t('Finish Time')}
            value={formatTaskTimestamp(props.log.finish_time)}
            mono
          />
          {properties?.origin_model_name ? (
            <DetailRow
              label={t('Original Model')}
              value={properties.origin_model_name}
              mono
            />
          ) : null}
          {properties?.upstream_model_name ? (
            <DetailRow
              label={t('Actual Model')}
              value={properties.upstream_model_name}
              mono
            />
          ) : null}
          {props.log.fail_reason ? (
            <DetailRow
              label={t('Fail Reason')}
              value={translateServerText(t, props.log.fail_reason)}
            />
          ) : null}
        </DetailSection>

        {request ? (
          <DetailSection label={t('Request Parameters')}>
            <VideoParameters request={request} />
            {details?.last_polling_error ? (
              <DetailRow
                label={t('Last Polling Error')}
                value={details.last_polling_error}
                mono
              />
            ) : null}
          </DetailSection>
        ) : null}

        {request ? <InputMedia request={request} /> : null}

        {responseData ? (
          <DetailSection label={t('Raw Upstream Response')}>
            <pre className='max-h-72 overflow-auto text-xs whitespace-pre-wrap'>
              {responseData}
            </pre>
          </DetailSection>
        ) : null}

        {props.isAdmin ? (
          <DetailSection
            label={t('Admin Only')}
            icon={
              <HugeiconsIcon
                icon={Shield01Icon}
                className='size-3.5 text-blue-500'
                strokeWidth={2}
              />
            }
          >
            <DetailRow
              label={t('User')}
              value={props.log.username || String(props.log.user_id)}
            />
            <DetailRow
              label={t('Channel')}
              value={`#${props.log.channel_id}`}
              mono
            />
            <DetailRow label={t('Group')} value={props.log.group || '-'} />
            <DetailRow
              label={t('Quota')}
              value={formatLogQuota(props.log.quota)}
              mono
            />
            {props.log.admin_info?.request_id ? (
              <DetailRow
                label={t('Request ID')}
                value={props.log.admin_info.request_id}
                mono
              />
            ) : null}
            {props.log.admin_info?.request_path ? (
              <DetailRow
                label={t('Request Path')}
                value={props.log.admin_info.request_path}
                mono
              />
            ) : null}
            {plugin ? (
              <>
                <DetailRow
                  label={t('Task Plugin')}
                  value={plugin.name || plugin.key}
                />
                <DetailRow label={t('Plugin key')} value={plugin.key} mono />
                <DetailRow
                  label={t('Version')}
                  value={plugin.version || '-'}
                  mono
                />
                {plugin.author ? (
                  <DetailRow
                    label={t('Plugin author')}
                    value={<PluginAuthorLink author={plugin.author} showUrl />}
                  />
                ) : null}
              </>
            ) : null}
          </DetailSection>
        ) : null}

        {props.isRoot && props.log.root_info ? (
          <DetailSection
            label={t('Root Diagnostics')}
            icon={
              <HugeiconsIcon
                icon={Wrench01Icon}
                className='size-3.5 text-amber-500'
                strokeWidth={2}
              />
            }
          >
            {runtime ? (
              <>
                <DetailRow
                  label={t('API Version')}
                  value={String(runtime.api_version)}
                  mono
                />
                <DetailRow
                  label={t('Plugin Generation')}
                  value={String(runtime.generation)}
                  mono
                />
              </>
            ) : null}
            {access.upstreamTaskId ? (
              <DetailRow
                label={t('Upstream Task ID')}
                value={access.upstreamTaskId}
                mono
              />
            ) : null}
            {access.nodeName ? (
              <DetailRow label={t('Node Name')} value={access.nodeName} mono />
            ) : null}
          </DetailSection>
        ) : null}
      </div>
    </Dialog>
  )
}

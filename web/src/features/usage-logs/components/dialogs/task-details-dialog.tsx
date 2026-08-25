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
import { useQuery } from '@tanstack/react-query'
import { Check, Copy, Download, ExternalLink, LoaderCircle } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { formatTimestampToDate } from '@/lib/format'

import { getTaskDetails, getTaskVideo } from '../../api'
import { taskStatusMapper } from '../../lib/mappers'
import { isExternalHttpUrl } from '../../lib/utils'
import type { TaskDetails, TaskLog } from '../../types'

function DetailRow(props: {
  label: string
  value: React.ReactNode
  mono?: boolean
}) {
  return (
    <div className='grid min-w-0 grid-cols-[6.5rem_minmax(0,1fr)] gap-3 text-xs'>
      <span className='text-muted-foreground'>{props.label}</span>
      <span className={`min-w-0 break-all ${props.mono ? 'font-mono' : ''}`}>
        {props.value}
      </span>
    </div>
  )
}

function DetailSection(props: { label: string; children: React.ReactNode }) {
  return (
    <section className='space-y-2.5'>
      <Label className='text-xs font-semibold'>{props.label}</Label>
      <div className='bg-muted/30 space-y-2 rounded-md border p-3'>
        {props.children}
      </div>
    </section>
  )
}

function CopyButton(props: { value: string }) {
  const { t } = useTranslation()
  const { copiedText, copyToClipboard } = useCopyToClipboard({ notify: false })
  return (
    <Button
      variant='ghost'
      size='sm'
      className='h-7 w-7 shrink-0 p-0'
      onClick={() => copyToClipboard(props.value)}
      title={t('Copy to clipboard')}
    >
      {copiedText === props.value ? (
        <Check className='size-3.5 text-green-600' />
      ) : (
        <Copy className='size-3.5' />
      )}
    </Button>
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

function parseResponseData(data: unknown): unknown {
  if (typeof data !== 'string') return data
  try {
    return JSON.parse(data)
  } catch {
    return null
  }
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

function collectImageSources(
  value: unknown,
  keyHint = '',
  result: string[] = []
): string[] {
  if (typeof value === 'string') {
    const source = getImageSource(value, keyHint)
    if (source && !result.includes(source)) {
      result.push(source)
    }
    return result
  }
  if (Array.isArray(value)) {
    value.forEach((item) => collectImageSources(item, keyHint, result))
    return result
  }
  if (value && typeof value === 'object') {
    Object.entries(value).forEach(([key, child]) =>
      collectImageSources(child, `${keyHint}.${key}`, result)
    )
  }
  return result
}

function VideoParameters(props: { details: TaskDetails }) {
  const { t } = useTranslation()
  const request = props.details.request
  if (!request) {
    return (
      <p className='text-muted-foreground text-xs'>
        {t('No request snapshot is available for this task')}
      </p>
    )
  }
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
              <CopyButton value={request.prompt} />
            </div>
          }
        />
      )}
    </>
  )
}

function InputMedia(props: { details: TaskDetails }) {
  const { t } = useTranslation()
  const media = props.details.request?.content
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
                <CopyButton value={item.url} />
                {item.isExternalHttpUrl ? (
                  <ExternalLink className='text-muted-foreground size-3.5 shrink-0' />
                ) : null}
              </div>
            </div>
          }
          mono
        />
      ))}
    </DetailSection>
  )
}

function OutputImages(props: { details: TaskDetails }) {
  const { t } = useTranslation()
  const sources = collectImageSources(parseResponseData(props.details.data))
  if (!sources.length) return null
  return (
    <DetailSection label={t('Generated images')}>
      <div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>
        {sources.map((source) => (
          <a
            key={source}
            href={source}
            target='_blank'
            rel='noopener noreferrer'
            className='block overflow-hidden rounded border'
          >
            <img
              src={source}
              alt={t('Generated image')}
              className='aspect-square w-full object-contain'
              loading='lazy'
            />
          </a>
        ))}
      </div>
    </DetailSection>
  )
}

function VideoPreview(props: { taskId: string }) {
  const { t } = useTranslation()
  const { data: videoObjectURL, isLoading } = useQuery({
    queryKey: ['task-video-preview', props.taskId],
    queryFn: async () => URL.createObjectURL(await getTaskVideo(props.taskId)),
    gcTime: 0,
    retry: false,
  })

  useEffect(() => {
    return () => {
      if (videoObjectURL) URL.revokeObjectURL(videoObjectURL)
    }
  }, [videoObjectURL])

  if (isLoading) {
    return (
      <div className='text-muted-foreground flex aspect-video items-center justify-center gap-2 rounded-md bg-black text-xs'>
        <LoaderCircle className='size-4 animate-spin' />
        {t('Loading')}
      </div>
    )
  }
  if (!videoObjectURL) return null

  return (
    <div className='space-y-2'>
      <video
        controls
        src={videoObjectURL}
        className='aspect-video w-full rounded-md bg-black'
      />
      <Button
        variant='outline'
        size='sm'
        render={<a href={videoObjectURL} download={`${props.taskId}.mp4`} />}
      >
        <Download className='size-3.5' />
        {t('Download')}
      </Button>
    </div>
  )
}

interface TaskDetailsDialogProps {
  log: TaskLog
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TaskDetailsDialog(props: TaskDetailsDialogProps) {
  const { t } = useTranslation()
  const { data, isLoading } = useQuery({
    queryKey: ['task-details', props.log.id],
    queryFn: () => getTaskDetails(props.log.id),
    enabled: props.open,
  })
  const details = data?.data
  const responseData = details ? renderResponseData(details.data) : ''
  let content: React.ReactNode
  if (isLoading) {
    content = (
      <div className='text-muted-foreground flex h-32 items-center justify-center gap-2 text-sm'>
        <LoaderCircle className='size-4 animate-spin' />
        {t('Loading')}
      </div>
    )
  } else if (!data?.success || !details) {
    content = (
      <div className='text-destructive py-6 text-sm'>
        {data?.message || t('Failed to load task details')}
      </div>
    )
  } else {
    content = (
      <div className='space-y-4 py-1'>
        <DetailSection label={t('Task')}>
          <DetailRow label={t('Task ID')} value={details.task_id} mono />
          <DetailRow
            label={t('Upstream Task ID')}
            value={details.upstream_task_id || '-'}
            mono
          />
          <DetailRow
            label={t('Status')}
            value={
              <StatusBadge
                label={t(
                  taskStatusMapper.getLabel(
                    details.status,
                    details.status || 'Submitting'
                  )
                )}
                variant={taskStatusMapper.getVariant(details.status)}
                size='sm'
                copyable={false}
              />
            }
          />
          <DetailRow label={t('Progress')} value={details.progress || '-'} />
          <DetailRow
            label={t('Submit Time')}
            value={formatTimestampToDate(details.submit_time, 'seconds')}
            mono
          />
          {details.start_time ? (
            <DetailRow
              label={t('Start Time')}
              value={formatTimestampToDate(details.start_time, 'seconds')}
              mono
            />
          ) : null}
          {details.finish_time ? (
            <DetailRow
              label={t('Finish Time')}
              value={formatTimestampToDate(details.finish_time, 'seconds')}
              mono
            />
          ) : null}
        </DetailSection>

        <DetailSection label={t('Request Parameters')}>
          <VideoParameters details={details} />
        </DetailSection>

        <InputMedia details={details} />

        <OutputImages details={details} />

        {details.status === 'SUCCESS' && (
          <DetailSection label={t('Result Preview')}>
            <VideoPreview taskId={details.task_id} />
          </DetailSection>
        )}

        {(details.fail_reason || details.last_polling_error) && (
          <DetailSection label={t('Error Details')}>
            <pre className='overflow-x-auto text-xs whitespace-pre-wrap text-red-600'>
              {details.fail_reason || details.last_polling_error}
            </pre>
          </DetailSection>
        )}

        {responseData && (
          <DetailSection label={t('Raw Upstream Response')}>
            <pre className='max-h-72 overflow-auto text-xs whitespace-pre-wrap'>
              {responseData}
            </pre>
          </DetailSection>
        )}
      </div>
    )
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Task Details')}
      description={t('View the complete details for this task')}
      contentClassName='min-w-0 sm:max-w-3xl'
      contentHeight='min(78dvh, 760px)'
      bodyClassName='pr-2 sm:pr-4'
    >
      <ScrollArea className='h-full pr-3'>{content}</ScrollArea>
    </Dialog>
  )
}

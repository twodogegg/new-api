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
import { Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useUpdateOption } from '@/features/system-settings/hooks/use-update-option'

import {
  EMPTY_IMAGE_MATRIX_PRICES,
  IMAGE_QUALITY_TIERS,
  IMAGE_SIZE_TIERS,
  VIDEO_PRICE_TIERS,
  imageMatrixCellKey,
  numericDraftRegex,
  parseImagePriceMatrixJson,
  parseNumericJson,
  serializeImagePriceMatrix,
  serializeNumericPrices,
  type ImageMatrixPrices,
  type ImageMatrixPriceKey,
  type ImageQualityTierKey,
  type ImageSizeTierKey,
} from './media-pricing-helpers'

type ImageModelEntry = {
  name: string
  mode: 'token' | 'per_size'
  sizeOnly: Record<'1k' | '2k' | '4k', string>
  matrix: ImageMatrixPrices
}

type VideoModelEntry = {
  name: string
  mode: 'token' | 'per_second'
  prices: Record<string, string>
  referencePrices: Record<string, string>
  defaultSeconds: string
}

type MediaPricingSectionProps = {
  imageSettings: string
  videoSettings: string
}

function parseImageSettings(
  raw: string
): { entries: ImageModelEntry[]; extras: Record<string, unknown> } {
  let parsed: Record<string, Record<string, unknown>> = {}
  try {
    const value: unknown = JSON.parse(raw || '{}')
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      parsed = value as Record<string, Record<string, unknown>>
    }
  } catch {
    // keep empty on invalid JSON; the save path rewrites the whole option
  }
  const entries: ImageModelEntry[] = Object.entries(parsed).map(
    ([name, config]) => {
      const record = config ?? {}
      return {
        name,
        mode: record.billing_mode === 'per_size' ? 'per_size' : 'token',
        sizeOnly: {
          '1k': record.price_1k == null ? '' : String(record.price_1k),
          '2k': record.price_2k == null ? '' : String(record.price_2k),
          '4k': record.price_4k == null ? '' : String(record.price_4k),
        },
        matrix: parseImagePriceMatrixJson(
          typeof record.price_matrix === 'string'
            ? record.price_matrix
            : JSON.stringify(record.price_matrix ?? '')
        ),
      }
    }
  )
  return { entries, extras: parsed }
}

function parseVideoSettings(
  raw: string
): { entries: VideoModelEntry[]; extras: Record<string, unknown> } {
  let parsed: Record<string, Record<string, unknown>> = {}
  try {
    const value: unknown = JSON.parse(raw || '{}')
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      parsed = value as Record<string, Record<string, unknown>>
    }
  } catch {
    // keep empty on invalid JSON; the save path rewrites the whole option
  }
  const entries: VideoModelEntry[] = Object.entries(parsed).map(
    ([name, config]) => {
      const record = config ?? {}
      const matrixString =
        typeof record.price_matrix === 'string'
          ? record.price_matrix
          : JSON.stringify(record.price_matrix ?? '')
      const referenceString =
        typeof record.reference_video_price_matrix === 'string'
          ? record.reference_video_price_matrix
          : JSON.stringify(record.reference_video_price_matrix ?? '')
      return {
        name,
        mode: record.billing_mode === 'per_second' ? 'per_second' : 'token',
        prices: parseNumericJson(matrixString),
        referencePrices: parseNumericJson(referenceString),
        defaultSeconds:
          record.default_seconds == null ? '' : String(record.default_seconds),
      }
    }
  )
  return { entries, extras: parsed }
}

function serializeImageSettings(
  entries: ImageModelEntry[],
  extras: Record<string, unknown>
): string {
  const output: Record<string, Record<string, unknown>> = {}
  for (const entry of entries) {
    const previous = extras[entry.name]
    const record: Record<string, unknown> =
      previous && typeof previous === 'object' ? { ...previous } : {}
    if (entry.mode === 'per_size') {
      record.billing_mode = 'per_size'
    } else {
      delete record.billing_mode
    }
    const sizeKeys = ['1k', '2k', '4k'] as const
    for (const size of sizeKeys) {
      const key = `price_${size}`
      const value = entry.sizeOnly[size]
      if (entry.mode === 'per_size' && value !== '' && Number.isFinite(Number(value))) {
        record[key] = Number(value)
      } else {
        delete record[key]
      }
    }
    const matrix = serializeImagePriceMatrix(entry.matrix)
    if (entry.mode === 'per_size' && matrix !== '') {
      record.price_matrix = JSON.parse(matrix)
    } else {
      delete record.price_matrix
    }
    output[entry.name] = record
  }
  return JSON.stringify(output)
}

function serializeVideoSettings(
  entries: VideoModelEntry[],
  extras: Record<string, unknown>
): string {
  const output: Record<string, Record<string, unknown>> = {}
  for (const entry of entries) {
    const previous = extras[entry.name]
    const record: Record<string, unknown> =
      previous && typeof previous === 'object' ? { ...previous } : {}
    if (entry.mode === 'per_second') {
      record.billing_mode = 'per_second'
    } else {
      delete record.billing_mode
    }
    const matrix = serializeNumericPrices(entry.prices)
    if (entry.mode === 'per_second' && matrix !== '') {
      record.price_matrix = JSON.parse(matrix)
    } else {
      delete record.price_matrix
    }
    const reference = serializeNumericPrices(entry.referencePrices)
    if (entry.mode === 'per_second' && reference !== '') {
      record.reference_video_price_matrix = JSON.parse(reference)
    } else {
      delete record.reference_video_price_matrix
    }
    if (
      entry.mode === 'per_second' &&
      /^\d+$/.test(entry.defaultSeconds) &&
      Number(entry.defaultSeconds) > 0
    ) {
      record.default_seconds = Number(entry.defaultSeconds)
    } else {
      delete record.default_seconds
    }
    output[entry.name] = record
  }
  return JSON.stringify(output)
}

export function MediaPricingSection({
  imageSettings,
  videoSettings,
}: MediaPricingSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const initialImage = useMemo(() => parseImageSettings(imageSettings), [imageSettings])
  const initialVideo = useMemo(() => parseVideoSettings(videoSettings), [videoSettings])

  const [imageEntries, setImageEntries] = useState<ImageModelEntry[]>(
    initialImage.entries
  )
  const [videoEntries, setVideoEntries] = useState<VideoModelEntry[]>(
    initialVideo.entries
  )
  const [newImageModel, setNewImageModel] = useState('')
  const [newVideoModel, setNewVideoModel] = useState('')

  const dirty =
    serializeImageSettings(imageEntries, initialImage.extras) !==
      (imageSettings || '{}') ||
    serializeVideoSettings(videoEntries, initialVideo.extras) !==
      (videoSettings || '{}')

  const handleSave = () => {
    updateOption.mutate({
      key: 'image_model_setting.models',
      value: serializeImageSettings(imageEntries, initialImage.extras),
    })
    updateOption.mutate({
      key: 'video_model_setting.models',
      value: serializeVideoSettings(videoEntries, initialVideo.extras),
    })
  }

  const addImageModel = () => {
    const name = newImageModel.trim()
    if (!name || imageEntries.some((entry) => entry.name === name)) return
    setImageEntries((current) => [
      ...current,
      {
        name,
        mode: 'per_size',
        sizeOnly: { '1k': '', '2k': '', '4k': '' },
        matrix: { ...EMPTY_IMAGE_MATRIX_PRICES },
      },
    ])
    setNewImageModel('')
  }

  const addVideoModel = () => {
    const name = newVideoModel.trim()
    if (!name || videoEntries.some((entry) => entry.name === name)) return
    setVideoEntries((current) => [
      ...current,
      { name, mode: 'per_second', prices: {}, referencePrices: {}, defaultSeconds: '' },
    ])
    setNewVideoModel('')
  }

  const setImageCell = (index: number, key: ImageMatrixPriceKey, value: string) => {
    setImageEntries((current) =>
      current.map((entry, i) =>
        i === index ? { ...entry, matrix: { ...entry.matrix, [key]: value } } : entry
      )
    )
  }

  const renderVideoTierGrid = (
    prices: Record<string, string>,
    onChange: (next: Record<string, string>) => void,
    unitKey: string
  ) => (
    <div className='grid gap-3 sm:grid-cols-3'>
      {VIDEO_PRICE_TIERS.map((key) => (
        <Field key={key}>
          <FieldLabel>{t(key === 'default' ? 'Default' : key)}</FieldLabel>
          <InputGroup>
            <InputGroupAddon>$</InputGroupAddon>
            <InputGroupInput
              inputMode='decimal'
              value={prices[key] || ''}
              onChange={(event) => {
                const value = event.target.value
                if (!numericDraftRegex.test(value)) return
                onChange({ ...prices, [key]: value })
              }}
            />
            <InputGroupAddon align='inline-end'>{t(unitKey)}</InputGroupAddon>
          </InputGroup>
        </Field>
      ))}
    </div>
  )

  return (
    <div className='space-y-4'>
      <Tabs defaultValue='video'>
        <TabsList className='grid w-full grid-cols-2'>
          <TabsTrigger value='video'>{t('Video model pricing')}</TabsTrigger>
          <TabsTrigger value='image'>{t('Image model pricing')}</TabsTrigger>
        </TabsList>

        <TabsContent value='video' className='pt-4'>
          <FieldDescription>
            {t(
              'Charge USD per second of generated video, by output resolution. Leave a tier empty to fall back to the default price. Default seconds is used for pre-charge when the request omits duration.'
            )}
          </FieldDescription>
          <div className='mt-3 space-y-4'>
            {videoEntries.map((entry, index) => (
              <FieldGroup
                key={entry.name}
                className='gap-4 rounded-lg border p-4'
              >
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-sm font-semibold'>{entry.name}</span>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() =>
                      setVideoEntries((current) =>
                        current.filter((_, i) => i !== index)
                      )
                    }
                  >
                    <Trash2 />
                  </Button>
                </div>
                <div className='flex flex-wrap items-center gap-2'>
                  {(['per_second', 'token'] as const).map((mode) => (
                    <Button
                      key={mode}
                      size='sm'
                      variant={entry.mode === mode ? 'default' : 'outline'}
                      onClick={() =>
                        setVideoEntries((current) =>
                          current.map((item, i) =>
                            i === index ? { ...item, mode } : item
                          )
                        )
                      }
                    >
                      {mode === 'per_second'
                        ? t('Per second')
                        : t('Token-based')}
                    </Button>
                  ))}
                </div>
                {entry.mode === 'per_second' && (
                  <FieldGroup className='gap-4'>
                    {renderVideoTierGrid(entry.prices, (next) => {
                      setVideoEntries((current) =>
                        current.map((item, i) =>
                          i === index ? { ...item, prices: next } : item
                        )
                      )
                    }, '/ sec')}
                    <Field>
                      <FieldLabel>{t('Default seconds')}</FieldLabel>
                      <Input
                        inputMode='numeric'
                        value={entry.defaultSeconds}
                        onChange={(event) => {
                          const value = event.target.value
                          if (value === '' || /^\d+$/.test(value)) {
                            setVideoEntries((current) =>
                              current.map((item, i) =>
                                i === index
                                  ? { ...item, defaultSeconds: value }
                                  : item
                              )
                            )
                          }
                        }}
                      />
                    </Field>
                    <FieldGroup className='gap-4 rounded-lg border p-4'>
                      <div>
                        <FieldLabel>{t('Reference Video')}</FieldLabel>
                        <FieldDescription>
                          {t(
                            'Per-second video pricing by output resolution'
                          )}
                        </FieldDescription>
                      </div>
                      {renderVideoTierGrid(
                        entry.referencePrices,
                        (next) => {
                          setVideoEntries((current) =>
                            current.map((item, i) =>
                              i === index
                                ? { ...item, referencePrices: next }
                                : item
                            )
                          )
                        },
                        '/ sec'
                      )}
                    </FieldGroup>
                  </FieldGroup>
                )}
              </FieldGroup>
            ))}
          </div>
          <div className='mt-3 flex items-center gap-2'>
            <Input
              placeholder={t('Model name')}
              value={newVideoModel}
              onChange={(event) => setNewVideoModel(event.target.value)}
              className='max-w-xs'
            />
            <Button variant='outline' onClick={addVideoModel}>
              {t('Add model')}
            </Button>
          </div>
        </TabsContent>

        <TabsContent value='image' className='pt-4'>
          <FieldDescription>
            {t(
              'Charge a flat price per image by size tier (1K / 2K / 4K) and optional quality (low / medium / high). Request pixel sizes such as 1024x1024 are auto-classified into these tiers. Leave a cell empty to fall back: size×quality → size-only → default.'
            )}
          </FieldDescription>
          <div className='mt-3 space-y-4'>
            {imageEntries.map((entry, index) => (
              <FieldGroup
                key={entry.name}
                className='gap-4 rounded-lg border p-4'
              >
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-sm font-semibold'>{entry.name}</span>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    onClick={() =>
                      setImageEntries((current) =>
                        current.filter((_, i) => i !== index)
                      )
                    }
                  >
                    <Trash2 />
                  </Button>
                </div>
                <div className='flex flex-wrap items-center gap-2'>
                  {(['per_size', 'token'] as const).map((mode) => (
                    <Button
                      key={mode}
                      size='sm'
                      variant={entry.mode === mode ? 'default' : 'outline'}
                      onClick={() =>
                        setImageEntries((current) =>
                          current.map((item, i) =>
                            i === index ? { ...item, mode } : item
                          )
                        )
                      }
                    >
                      {mode === 'per_size' ? t('Per Request') : t('Token-based')}
                    </Button>
                  ))}
                </div>
                {entry.mode === 'per_size' && (
                  <FieldGroup className='gap-4'>
                    <div className='space-y-2'>
                      <FieldLabel>
                        {t('Size-only fallback (no quality)')}
                      </FieldLabel>
                      <div className='grid gap-3 sm:grid-cols-3'>
                        {(['1k', '2k', '4k'] as const).map((size) => (
                          <Field key={size}>
                            <FieldLabel>{size.toUpperCase()}</FieldLabel>
                            <InputGroup>
                              <InputGroupAddon>$</InputGroupAddon>
                              <InputGroupInput
                                inputMode='decimal'
                                value={entry.sizeOnly[size]}
                                onChange={(event) => {
                                  const value = event.target.value
                                  if (!numericDraftRegex.test(value)) return
                                  setImageEntries((current) =>
                                    current.map((item, i) =>
                                      i === index
                                        ? {
                                            ...item,
                                            sizeOnly: {
                                              ...item.sizeOnly,
                                              [size]: value,
                                            },
                                          }
                                        : item
                                    )
                                  )
                                }}
                              />
                              <InputGroupAddon align='inline-end'>
                                {t('/ img')}
                              </InputGroupAddon>
                            </InputGroup>
                          </Field>
                        ))}
                      </div>
                    </div>
                    <div className='space-y-2'>
                      <FieldLabel>
                        {t('Price matrix (size × quality)')}
                      </FieldLabel>
                      <FieldDescription>
                        {t(
                          'Optional. Fill only the tiers you need. Empty cells use the fallbacks above.'
                        )}
                      </FieldDescription>
                      <div className='overflow-x-auto rounded-md border'>
                        <table className='w-full min-w-[320px] border-collapse text-sm'>
                          <thead>
                            <tr className='bg-muted/40'>
                              <th className='text-muted-foreground px-2 py-2 text-left font-medium'>
                                {t('Size')}
                              </th>
                              {IMAGE_QUALITY_TIERS.map((quality) => (
                                <th
                                  key={quality}
                                  className='text-muted-foreground px-2 py-2 text-left font-medium'
                                >
                                  {t(
                                    quality === 'low'
                                      ? 'Low'
                                      : quality === 'medium'
                                        ? 'Medium'
                                        : 'High'
                                  )}
                                </th>
                              ))}
                            </tr>
                          </thead>
                          <tbody>
                            {IMAGE_SIZE_TIERS.map((size) => (
                              <tr key={size} className='border-t'>
                                <td className='px-2 py-2 font-medium uppercase'>
                                  {size}
                                </td>
                                {IMAGE_QUALITY_TIERS.map((quality) => {
                                  const key = imageMatrixCellKey(
                                    size as ImageSizeTierKey,
                                    quality as ImageQualityTierKey
                                  )
                                  return (
                                    <td key={key} className='px-2 py-1.5'>
                                      <InputGroup>
                                        <InputGroupAddon>$</InputGroupAddon>
                                        <InputGroupInput
                                          inputMode='decimal'
                                          aria-label={`${size} ${quality}`}
                                          value={entry.matrix[key]}
                                          onChange={(event) =>
                                            setImageCell(
                                              index,
                                              key,
                                              event.target.value
                                            )
                                          }
                                        />
                                      </InputGroup>
                                    </td>
                                  )
                                })}
                              </tr>
                            ))}
                            <tr className='border-t'>
                              <td className='px-2 py-2 font-medium'>
                                {t('Default')}
                              </td>
                              <td
                                className='px-2 py-1.5'
                                colSpan={IMAGE_QUALITY_TIERS.length}
                              >
                                <InputGroup>
                                  <InputGroupAddon>$</InputGroupAddon>
                                  <InputGroupInput
                                    inputMode='decimal'
                                    aria-label={t('Default')}
                                    value={entry.matrix.default}
                                    onChange={(event) =>
                                      setImageCell(
                                        index,
                                        'default',
                                        event.target.value
                                      )
                                    }
                                  />
                                  <InputGroupAddon align='inline-end'>
                                    {t('/ img')}
                                  </InputGroupAddon>
                                </InputGroup>
                              </td>
                            </tr>
                          </tbody>
                        </table>
                      </div>
                    </div>
                  </FieldGroup>
                )}
              </FieldGroup>
            ))}
          </div>
          <div className='mt-3 flex items-center gap-2'>
            <Input
              placeholder={t('Model name')}
              value={newImageModel}
              onChange={(event) => setNewImageModel(event.target.value)}
              className='max-w-xs'
            />
            <Button variant='outline' onClick={addImageModel}>
              {t('Add model')}
            </Button>
          </div>
        </TabsContent>
      </Tabs>

      <div className='flex items-center gap-3'>
        <Button onClick={handleSave} disabled={!dirty || updateOption.isPending}>
          {updateOption.isPending ? t('Saving...') : t('Save')}
        </Button>
        {dirty && (
          <span className='text-muted-foreground text-sm'>
            {t('Unsaved changes')}
          </span>
        )}
      </div>
    </div>
  )
}

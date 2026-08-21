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
import * as z from 'zod'

import { combineBillingExpr } from '@/features/pricing/lib/billing-expr'

import { formatPricingNumber } from './pricing-format'

export const createModelPricingSchema = (t: (key: string) => string) =>
  z.object({
    name: z.string().min(1, t('Model name is required')),
    price: z.string().optional(),
    ratio: z.string().optional(),
    cacheRatio: z.string().optional(),
    createCacheRatio: z.string().optional(),
    completionRatio: z.string().optional(),
    imageRatio: z.string().optional(),
    audioRatio: z.string().optional(),
    audioCompletionRatio: z.string().optional(),
  })

export type ModelPricingFormValues = z.infer<
  ReturnType<typeof createModelPricingSchema>
>

export type PricingMode =
  | 'per-token'
  | 'utf8_bytes'
  | 'per-request'
  | 'tiered_expr'

export type LaneKey =
  | 'completion'
  | 'cache'
  | 'createCache'
  | 'image'
  | 'audioInput'
  | 'audioOutput'

export type ModelRatioData = {
  name: string
  price?: string
  ratio?: string
  cacheRatio?: string
  createCacheRatio?: string
  completionRatio?: string
  imageRatio?: string
  audioRatio?: string
  audioCompletionRatio?: string
  billingMode?: PricingMode
  billingExpr?: string
  requestRuleExpr?: string
  price1k?: string
  price2k?: string
  price4k?: string
  priceMatrixJson?: string
  videoPriceMatrixJson?: string
  videoReferencePriceMatrixJson?: string
  videoDefaultSeconds?: string
  perRequestSubMode?: 'fixed' | 'per-resolution' | 'per-second'
}

export type PreviewRow = {
  key: string
  label: string
  value: string
  multiline?: boolean
}

export const numericDraftRegex = /^(\d+(\.\d*)?|\.\d*)?$/

export const VIDEO_PRICE_TIERS = ['480p', '720p', '1080p', '4k', 'default']

export function parseNumericJson(raw?: string | null): Record<string, string> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {}
    }
    return Object.fromEntries(
      Object.entries(parsed as Record<string, unknown>)
        .filter(([, value]) => Number.isFinite(Number(value)))
        .map(([key, value]) => [key, String(value)])
    )
  } catch {
    return {}
  }
}

export function serializeNumericPrices(prices: Record<string, string>): string {
  const entries = Object.entries(prices)
    .filter(([, value]) => value !== '' && Number.isFinite(Number(value)))
    .map(([key, value]) => [key, Number(value)])
  return entries.length > 0
    ? JSON.stringify(Object.fromEntries(entries), null, 2)
    : ''
}

/** Canonical image size tiers used by per-resolution billing. */
export const IMAGE_SIZE_TIERS = ['1k', '2k', '4k'] as const
export type ImageSizeTierKey = (typeof IMAGE_SIZE_TIERS)[number]

/** Canonical image quality tiers used by the size × quality matrix. */
export const IMAGE_QUALITY_TIERS = ['low', 'medium', 'high'] as const
export type ImageQualityTierKey = (typeof IMAGE_QUALITY_TIERS)[number]

/** Matrix cell key, e.g. "1k_high", plus optional "default". */
export type ImageMatrixPriceKey =
  | `${ImageSizeTierKey}_${ImageQualityTierKey}`
  | 'default'

export type ImageMatrixPrices = Record<ImageMatrixPriceKey, string>

export const EMPTY_IMAGE_MATRIX_PRICES: ImageMatrixPrices = {
  '1k_low': '',
  '1k_medium': '',
  '1k_high': '',
  '2k_low': '',
  '2k_medium': '',
  '2k_high': '',
  '4k_low': '',
  '4k_medium': '',
  '4k_high': '',
  default: '',
}

export function imageMatrixCellKey(
  size: ImageSizeTierKey,
  quality: ImageQualityTierKey
): ImageMatrixPriceKey {
  return `${size}_${quality}`
}

/**
 * Parse stored price_matrix JSON into draft form values.
 * Unknown keys are ignored so sparse admin configs stay sparse.
 */
export function parseImagePriceMatrixJson(
  raw?: string | null
): ImageMatrixPrices {
  const next: ImageMatrixPrices = { ...EMPTY_IMAGE_MATRIX_PRICES }
  if (!raw || !raw.trim()) return next

  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return next
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return next
  }

  for (const [rawKey, rawValue] of Object.entries(
    parsed as Record<string, unknown>
  )) {
    const key = rawKey.toLowerCase().trim() as ImageMatrixPriceKey
    if (!(key in EMPTY_IMAGE_MATRIX_PRICES)) continue
    if (rawValue === '' || rawValue == null) continue
    const num = Number(rawValue)
    if (!Number.isFinite(num)) continue
    next[key] = String(rawValue)
  }
  return next
}

/**
 * Serialize the visual matrix into price_matrix JSON for storage.
 * Empty cells are omitted so billing can fall back per-tier.
 */
export function serializeImagePriceMatrix(prices: ImageMatrixPrices): string {
  const matrix: Record<string, number> = {}
  for (const [key, value] of Object.entries(prices)) {
    if (value === '' || value == null) continue
    const num = Number(value)
    if (!Number.isFinite(num) || num < 0) continue
    matrix[key] = num
  }
  if (Object.keys(matrix).length === 0) return ''
  return JSON.stringify(matrix, null, 2)
}

/** Compact preview lines for filled matrix cells only. */
export function formatImageMatrixPreview(
  prices: ImageMatrixPrices,
  t: (key: string) => string
): string[] {
  const qualityLabel: Record<ImageQualityTierKey, string> = {
    low: t('Low'),
    medium: t('Medium'),
    high: t('High'),
  }
  const lines: string[] = []
  for (const size of IMAGE_SIZE_TIERS) {
    for (const quality of IMAGE_QUALITY_TIERS) {
      const key = imageMatrixCellKey(size, quality)
      const value = prices[key]
      if (value === '') continue
      lines.push(`${size.toUpperCase()} · ${qualityLabel[quality]}: $${value}`)
    }
  }
  if (prices.default !== '') {
    lines.push(`${t('Default')}: $${prices.default}`)
  }
  return lines
}

export const EMPTY_LANE_PRICES: Record<LaneKey, string> = {
  completion: '',
  cache: '',
  createCache: '',
  image: '',
  audioInput: '',
  audioOutput: '',
}

export const EMPTY_LANE_ENABLED: Record<LaneKey, boolean> = {
  completion: false,
  cache: false,
  createCache: false,
  image: false,
  audioInput: false,
  audioOutput: false,
}

export const ratioFieldByLane: Record<LaneKey, keyof ModelPricingFormValues> = {
  completion: 'completionRatio',
  cache: 'cacheRatio',
  createCache: 'createCacheRatio',
  image: 'imageRatio',
  audioInput: 'audioRatio',
  audioOutput: 'audioCompletionRatio',
}

export const laneConfigs: Array<{
  key: LaneKey
  titleKey: string
  descriptionKey: string
  placeholder: string
}> = [
  {
    key: 'completion',
    titleKey: 'Completion price',
    descriptionKey: 'Output token price for generated tokens.',
    placeholder: '15',
  },
  {
    key: 'cache',
    titleKey: 'Cache read price',
    descriptionKey: 'Token price for cache reads.',
    placeholder: '0.3',
  },
  {
    key: 'createCache',
    titleKey: 'Cache write price',
    descriptionKey: 'Token price for creating cache entries.',
    placeholder: '3.75',
  },
  {
    key: 'image',
    titleKey: 'Image input price',
    descriptionKey: 'Token price for image input.',
    placeholder: '2.5',
  },
  {
    key: 'audioInput',
    titleKey: 'Audio input price',
    descriptionKey: 'Token price for audio input.',
    placeholder: '3.81',
  },
  {
    key: 'audioOutput',
    titleKey: 'Audio output price',
    descriptionKey: 'Token price for audio output.',
    placeholder: '15.11',
  },
]

export function hasValue(value: unknown): boolean {
  return (
    value !== '' && value !== null && value !== undefined && value !== false
  )
}

export function toNumberOrNull(value: unknown): number | null {
  if (!hasValue(value) && value !== 0) return null
  const num = Number(value)
  return Number.isFinite(num) ? num : null
}

function ratioToBasePrice(ratio: unknown): string {
  const num = toNumberOrNull(ratio)
  if (num === null) return ''
  return formatPricingNumber(num * 2)
}

function deriveLanePrice(
  ratio: unknown,
  denominator: unknown,
  fallback = ''
): string {
  const ratioNumber = toNumberOrNull(ratio)
  const denominatorNumber = toNumberOrNull(denominator)
  if (ratioNumber === null || denominatorNumber === null) return fallback
  return formatPricingNumber(ratioNumber * denominatorNumber)
}

export function createInitialLaneState(data?: ModelRatioData | null) {
  if (!data) {
    return {
      promptPrice: '',
      prices: { ...EMPTY_LANE_PRICES },
      enabled: { ...EMPTY_LANE_ENABLED },
    }
  }

  const promptPrice = ratioToBasePrice(data.ratio)
  const audioInputPrice = deriveLanePrice(data.audioRatio, promptPrice)
  const prices: Record<LaneKey, string> = {
    completion: deriveLanePrice(data.completionRatio, promptPrice),
    cache: deriveLanePrice(data.cacheRatio, promptPrice),
    createCache: deriveLanePrice(data.createCacheRatio, promptPrice),
    image: deriveLanePrice(data.imageRatio, promptPrice),
    audioInput: audioInputPrice,
    audioOutput: deriveLanePrice(data.audioCompletionRatio, audioInputPrice),
  }

  return {
    promptPrice,
    prices,
    enabled: {
      completion: hasValue(data.completionRatio),
      cache: hasValue(data.cacheRatio),
      createCache: hasValue(data.createCacheRatio),
      image: hasValue(data.imageRatio),
      audioInput: hasValue(data.audioRatio),
      audioOutput: hasValue(data.audioCompletionRatio),
    },
  }
}

export function buildPreviewRows(
  values: ModelPricingFormValues,
  mode: PricingMode,
  billingExpr: string,
  requestRuleExpr: string,
  promptPrice: string,
  lanePrices: Record<LaneKey, string>,
  laneEnabled: Record<LaneKey, boolean>,
  t: (key: string) => string,
  perRequestPricing?: {
    subMode: 'fixed' | 'per-resolution' | 'per-second'
    imagePrices: Record<'1K' | '2K' | '4K', string>
    /** @deprecated prefer imageMatrixPrices; still accepted for callers */
    imageMatrix?: string
    imageMatrixPrices?: ImageMatrixPrices
    videoPrices: Record<string, string>
    videoReferencePrices: Record<string, string>
    videoDefaultSeconds: string
  }
): PreviewRow[] {
  if (mode === 'tiered_expr') {
    const effectiveExpr = combineBillingExpr(billingExpr, requestRuleExpr)
    return [
      { key: 'mode', label: 'BillingMode', value: 'tiered_expr' },
      {
        key: 'expr',
        label: t('Expression'),
        value: effectiveExpr || t('Empty'),
        multiline: true,
      },
    ]
  }

  if (mode === 'per-request') {
    if (perRequestPricing?.subMode === 'per-resolution') {
      const rows: PreviewRow[] = (['1K', '2K', '4K'] as const).map((tier) => ({
        key: `image-${tier}`,
        label: `${tier} (${t('size only')})`,
        value: perRequestPricing.imagePrices[tier]
          ? `$${perRequestPricing.imagePrices[tier]}`
          : t('Empty'),
      }))
      const matrixPrices =
        perRequestPricing.imageMatrixPrices ??
        parseImagePriceMatrixJson(perRequestPricing.imageMatrix)
      const matrixLines = formatImageMatrixPreview(matrixPrices, t)
      if (matrixLines.length > 0) {
        rows.push({
          key: 'image-matrix',
          label: t('Size × quality'),
          value: matrixLines.join('\n'),
          multiline: true,
        })
      }
      return rows
    }

    if (perRequestPricing?.subMode === 'per-second') {
      const rows: PreviewRow[] = [
        ...['480p', '720p', '1080p', '4k', 'default'].map((tier) => ({
          key: `video-${tier}`,
          label: tier.toUpperCase(),
          value: perRequestPricing.videoPrices[tier] || t('Empty'),
        })),
        {
          key: 'video-default-seconds',
          label: t('Default seconds'),
          value: perRequestPricing.videoDefaultSeconds || t('Empty'),
        },
      ]
      const referencePrices = Object.entries(
        perRequestPricing.videoReferencePrices
      ).filter(([, price]) => price !== '')
      if (referencePrices.length > 0) {
        rows.push({
          key: 'video-reference-prices',
          label: t('Reference Video'),
          value: referencePrices
            .map(([tier, price]) => `${tier}: $${price}`)
            .join('\n'),
          multiline: true,
        })
      }
      return rows
    }

    return [
      {
        key: 'price',
        label: 'ModelPrice',
        value: values.price || t('Empty'),
      },
    ]
  }

  if (mode === 'utf8_bytes') {
    return [
      { key: 'mode', label: 'BillingMode', value: 'utf8_bytes' },
      {
        key: 'inputPrice',
        label: t('Input price'),
        value: promptPrice ? `$${promptPrice}` : t('Empty'),
      },
    ]
  }

  return [
    {
      key: 'inputPrice',
      label: t('Input price'),
      value: promptPrice ? `$${promptPrice}` : t('Empty'),
    },
    {
      key: 'completion',
      label: t('Completion price'),
      value:
        laneEnabled.completion && lanePrices.completion
          ? `$${lanePrices.completion}`
          : t('Empty'),
    },
    {
      key: 'cache',
      label: t('Cache read price'),
      value:
        laneEnabled.cache && lanePrices.cache
          ? `$${lanePrices.cache}`
          : t('Empty'),
    },
    {
      key: 'createCache',
      label: t('Cache write price'),
      value:
        laneEnabled.createCache && lanePrices.createCache
          ? `$${lanePrices.createCache}`
          : t('Empty'),
    },
    {
      key: 'image',
      label: t('Image input price'),
      value:
        laneEnabled.image && lanePrices.image
          ? `$${lanePrices.image}`
          : t('Empty'),
    },
    {
      key: 'audio',
      label: t('Audio input price'),
      value:
        laneEnabled.audioInput && lanePrices.audioInput
          ? `$${lanePrices.audioInput}`
          : t('Empty'),
    },
    {
      key: 'audioCompletion',
      label: t('Audio output price'),
      value:
        laneEnabled.audioOutput && lanePrices.audioOutput
          ? `$${lanePrices.audioOutput}`
          : t('Empty'),
    },
  ]
}

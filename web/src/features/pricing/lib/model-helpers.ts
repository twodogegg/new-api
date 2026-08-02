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
import { EXCLUDED_GROUPS, FILTER_ALL, QUOTA_TYPE_VALUES } from '../constants'
import type { PricingModel } from '../types'

// ----------------------------------------------------------------------------
// Model Helper Utilities
// ----------------------------------------------------------------------------

/**
 * Get available groups for a model
 */
export function getAvailableGroups(
  model: PricingModel,
  usableGroup: Record<string, { desc: string; ratio: number }>
): string[] {
  const modelEnableGroups = Array.isArray(model.enable_groups)
    ? model.enable_groups
    : []

  return Object.keys(usableGroup)
    .filter((g) => !EXCLUDED_GROUPS.includes(g))
    .filter((g) => modelEnableGroups.includes(g))
}

/**
 * Read a configured group ratio while preserving valid zero ratios.
 */
export function getConfiguredGroupRatio(
  groupRatio: Record<string, number>,
  group: string
): number {
  const ratio = groupRatio[group]
  return typeof ratio === 'number' && Number.isFinite(ratio) ? ratio : 1
}

/**
 * Resolve the group ratio used by model square summary prices.
 *
 * When no specific group is selected, the model square shows the best price
 * available to the viewer. When a group filter is active, it shows that
 * group's price instead.
 */
export function getDisplayGroupRatio(
  model: PricingModel,
  selectedGroup?: string
): number {
  const modelEnableGroups = Array.isArray(model.enable_groups)
    ? model.enable_groups
    : []
  const groupRatio = model.group_ratio || {}

  if (
    selectedGroup &&
    selectedGroup !== FILTER_ALL &&
    modelEnableGroups.includes(selectedGroup)
  ) {
    return getConfiguredGroupRatio(groupRatio, selectedGroup)
  }

  if (modelEnableGroups.length === 0) {
    return 1
  }

  let minRatio = Number.POSITIVE_INFINITY

  for (const group of modelEnableGroups) {
    const ratio = groupRatio[group]
    if (
      typeof ratio === 'number' &&
      Number.isFinite(ratio) &&
      ratio < minRatio
    ) {
      minRatio = ratio
    }
  }

  return minRatio === Number.POSITIVE_INFINITY ? 1 : minRatio
}

/**
 * Replace model placeholder in endpoint path
 */
export function replaceModelInPath(path: string, modelName: string): string {
  return path.replaceAll('{model}', modelName)
}

/**
 * Check if model is token-based pricing
 */
export function isTokenBasedModel(model: PricingModel): boolean {
  return model.quota_type === QUOTA_TYPE_VALUES.TOKEN
}

type ImagePerSizePrices = NonNullable<PricingModel['image_per_size_prices']>

export type ImageSummaryPriceEntry = {
  label: '1K' | '2K' | '4K'
  key: 'price_1k' | 'price_2k' | 'price_4k'
  matrixKey: '1k_medium' | '2k_medium' | '4k_medium'
  value: number
}

const IMAGE_SUMMARY_PRICE_TIERS = [
  {
    label: '1K',
    key: 'price_1k',
    matrixKey: '1k_medium',
  },
  {
    label: '2K',
    key: 'price_2k',
    matrixKey: '2k_medium',
  },
  {
    label: '4K',
    key: 'price_4k',
    matrixKey: '4k_medium',
  },
] as const

function getImageSummaryPriceValue(
  prices: ImagePerSizePrices,
  tier: (typeof IMAGE_SUMMARY_PRICE_TIERS)[number]
): number {
  const matrix = prices.price_matrix ?? {}
  const matrixValue = matrix[tier.matrixKey]
  if (Number.isFinite(matrixValue)) return matrixValue

  const legacyValue = prices[tier.key]
  if (Number.isFinite(legacyValue)) return legacyValue

  const defaultValue = matrix.default
  return Number.isFinite(defaultValue) ? defaultValue : 0
}

/**
 * Size-only summary used by cards and group tables.
 * When a quality matrix exists, use the medium quality row so summaries match
 * the detailed matrix instead of stale legacy price_1k/2k/4k values.
 */
export function getImageSummaryPriceEntries(
  prices: ImagePerSizePrices
): ImageSummaryPriceEntry[] {
  return IMAGE_SUMMARY_PRICE_TIERS.map((tier) => ({
    ...tier,
    value: getImageSummaryPriceValue(prices, tier),
  }))
}

const IMAGE_QUALITY_ORDER = ['low', 'medium', 'high'] as const

const IMAGE_QUALITY_LABEL: Record<
  (typeof IMAGE_QUALITY_ORDER)[number],
  'Low' | 'Medium' | 'High'
> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
}

export type ImageDetailPriceEntry = {
  /** Stable key, e.g. "1k_high" or "1k" or "default". */
  key: string
  /** Display label, e.g. "1K · High". */
  label: string
  sizeLabel: '1K' | '2K' | '4K' | 'Default'
  qualityLabel?: 'Low' | 'Medium' | 'High'
  value: number
}

/**
 * True when the model has at least one size×quality matrix cell configured.
 */
export function hasImageQualityMatrix(prices?: ImagePerSizePrices | null): boolean {
  if (!prices?.price_matrix) return false
  return Object.keys(prices.price_matrix).some((key) => {
    const k = key.toLowerCase()
    return IMAGE_QUALITY_ORDER.some((q) => k.endsWith(`_${q}`))
  })
}

/**
 * Detail-page entries: prefer explicit size×quality matrix cells (sparse).
 * Falls back to size-only summary when no quality cells are configured.
 * Labels are English source strings for i18n (`1K · High`, `Default`, `1K`).
 */
export function getImageDetailPriceEntries(
  prices: ImagePerSizePrices
): ImageDetailPriceEntry[] {
  const matrix = prices.price_matrix ?? {}
  const qualityEntries: ImageDetailPriceEntry[] = []

  for (const size of ['1k', '2k', '4k'] as const) {
    for (const quality of IMAGE_QUALITY_ORDER) {
      const key = `${size}_${quality}`
      const value = matrix[key]
      if (!Number.isFinite(value)) continue
      const qualityLabel = IMAGE_QUALITY_LABEL[quality]
      const sizeLabel = size.toUpperCase() as '1K' | '2K' | '4K'
      qualityEntries.push({
        key,
        // Keep a stable English composite for display; UI can still t() parts.
        label: `${sizeLabel} · ${qualityLabel}`,
        sizeLabel,
        qualityLabel,
        value,
      })
    }
  }

  if (Number.isFinite(matrix.default)) {
    qualityEntries.push({
      key: 'default',
      label: 'Default',
      sizeLabel: 'Default',
      value: matrix.default,
    })
  }

  if (qualityEntries.length > 0) {
    return qualityEntries
  }

  return getImageSummaryPriceEntries(prices).map((entry) => ({
    key: entry.key,
    label: entry.label,
    sizeLabel: entry.label,
    value: entry.value,
  }))
}

/** Localize a detail price row label via t(). */
export function formatImageDetailPriceLabel(
  entry: ImageDetailPriceEntry,
  t: (key: string) => string
): string {
  if (entry.qualityLabel) {
    return `${entry.sizeLabel} · ${t(entry.qualityLabel)}`
  }
  if (entry.sizeLabel === 'Default') {
    return t('Default')
  }
  return entry.label
}

/** Preferred display order for video resolution price tiers. */
export const VIDEO_RESOLUTION_ORDER = [
  '480p',
  '720p',
  '1080p',
  '4k',
  'default',
] as const

/**
 * Return video price matrix entries in preferred resolution order.
 * Only includes keys present in the matrix (does not invent missing tiers).
 */
export function getOrderedVideoPriceEntries(
  matrix: Record<string, number>
): Array<[string, number]> {
  const preferredSet = new Set<string>(VIDEO_RESOLUTION_ORDER)
  const preferred = VIDEO_RESOLUTION_ORDER.filter(
    (key) => matrix[key] != null && Number.isFinite(matrix[key])
  ).map((key) => [key, matrix[key]] as [string, number])
  const rest = Object.entries(matrix)
    .filter(([key, value]) => !preferredSet.has(key) && Number.isFinite(value))
    .sort(([a], [b]) => a.localeCompare(b))
  return [...preferred, ...rest]
}

/**
 * True when model uses per-second video billing.
 * Primary signal is video_billing_mode from the API; matrix may be empty
 * (still show the per-second badge / empty-tier message, never fall back to tokens).
 */
export function isVideoPerSecondModel(model: PricingModel): boolean {
  return model.video_billing_mode === 'per_second'
}

/**
 * Safe price matrix for a per-second video model (empty object when unset).
 */
export function getVideoPriceMatrix(
  model: PricingModel
): Record<string, number> {
  return model.video_per_second_prices?.price_matrix ?? {}
}

export function isUTF8BytesModel(model: PricingModel): boolean {
  return model.billing_mode === 'utf8_bytes'
}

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

/** Draft-regex shared by every decimal price input. */
export const numericDraftRegex = /^(\d+(\.\d*)?|\.\d*)?$/

/** Canonical video resolution tiers used by per-second billing. */
export const VIDEO_PRICE_TIERS = ['480p', '720p', '1080p', '4k', 'default']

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
  return JSON.stringify(matrix)
}

/** Parse a flat numeric map (video price matrices) into draft strings. */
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

/** Serialize a flat numeric draft map; empty values are omitted. */
export function serializeNumericPrices(prices: Record<string, string>): string {
  const entries = Object.entries(prices)
    .filter(([, value]) => value !== '' && Number.isFinite(Number(value)))
    .map(([key, value]) => [key, Number(value)])
  return entries.length > 0
    ? JSON.stringify(Object.fromEntries(entries))
    : ''
}

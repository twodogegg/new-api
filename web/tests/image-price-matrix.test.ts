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
import { describe, expect, test } from 'bun:test'

import {
  EMPTY_IMAGE_MATRIX_PRICES,
  formatImageMatrixPreview,
  parseImagePriceMatrixJson,
  serializeImagePriceMatrix,
} from '../src/features/system-settings/models/model-pricing-core'

describe('image price matrix helpers', () => {
  test('parses sparse size×quality keys case-insensitively', () => {
    const prices = parseImagePriceMatrixJson(
      JSON.stringify({
        '1K_HIGH': 0.08,
        '2k_medium': 0.12,
        default: 0.05,
        ignored_key: 1,
      })
    )

    expect(prices['1k_high']).toBe('0.08')
    expect(prices['2k_medium']).toBe('0.12')
    expect(prices.default).toBe('0.05')
    expect(prices['1k_low']).toBe('')
    expect(prices['4k_high']).toBe('')
  })

  test('serializes only filled cells', () => {
    const json = serializeImagePriceMatrix({
      ...EMPTY_IMAGE_MATRIX_PRICES,
      '1k_high': '0.08',
      '4k_low': '0.2',
      default: '0.05',
      '2k_medium': '',
    })

    expect(JSON.parse(json)).toEqual({
      '1k_high': 0.08,
      '4k_low': 0.2,
      default: 0.05,
    })
  })

  test('round-trips filled matrix values', () => {
    const original = {
      ...EMPTY_IMAGE_MATRIX_PRICES,
      '1k_low': '0.01',
      '2k_high': '0.16',
      default: '0.04',
    }
    const reparsed = parseImagePriceMatrixJson(
      serializeImagePriceMatrix(original)
    )
    expect(reparsed['1k_low']).toBe('0.01')
    expect(reparsed['2k_high']).toBe('0.16')
    expect(reparsed.default).toBe('0.04')
    expect(reparsed['1k_high']).toBe('')
  })

  test('formats preview lines for filled cells only', () => {
    const lines = formatImageMatrixPreview(
      {
        ...EMPTY_IMAGE_MATRIX_PRICES,
        '1k_high': '0.08',
        default: '0.05',
      },
      (key) => key
    )
    expect(lines).toEqual(['1K · High: $0.08', 'Default: $0.05'])
  })

  test('empty matrix serializes to empty string', () => {
    expect(serializeImagePriceMatrix({ ...EMPTY_IMAGE_MATRIX_PRICES })).toBe('')
    expect(parseImagePriceMatrixJson('')).toEqual(EMPTY_IMAGE_MATRIX_PRICES)
    expect(parseImagePriceMatrixJson('not-json')).toEqual(
      EMPTY_IMAGE_MATRIX_PRICES
    )
  })
})

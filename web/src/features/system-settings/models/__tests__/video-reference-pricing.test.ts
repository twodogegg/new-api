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
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'

import { serializeNumericPrices } from '../model-pricing-core'
import { buildModelSnapshots } from '../model-pricing-snapshots'

describe('Reference video pricing', () => {
  test('preserves reference price tiers for visual editing', () => {
    const [snapshot] = buildModelSnapshots({
      modelPrice: '{"doubao-seedance-2.0":0}',
      modelRatio: '{}',
      cacheRatio: '{}',
      createCacheRatio: '{}',
      completionRatio: '{}',
      imageRatio: '{}',
      audioRatio: '{}',
      audioCompletionRatio: '{}',
      billingMode: '{}',
      billingExpr: '{}',
      imageModelSetting: '{}',
      videoModelSetting: JSON.stringify({
        'doubao-seedance-2.0': {
          billing_mode: 'per_second',
          price_matrix: { '720p': 1 },
          reference_video_price_matrix: { '720p': 0.7 },
        },
      }),
    })

    assert.equal(snapshot?.perRequestSubMode, 'per-second')
    assert.equal(snapshot?.videoReferencePriceMatrixJson, '{\n  "720p": 0.7\n}')
    assert.equal(
      serializeNumericPrices({ '720p': '0.7', ignored: '' }),
      '{\n  "720p": 0.7\n}'
    )
  })
})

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
import { describe, expect, test } from 'vitest'

import { formatDurationText } from '../column-helpers'

const units = (key: string): string =>
  ({ h: '小时', m: '分', seconds: '秒' })[key] || key

describe('task duration formatting', () => {
  test('uses seconds below one minute and decomposes longer durations', () => {
    expect(formatDurationText(59, units)).toBe('59秒')
    expect(formatDurationText(61, units)).toBe('1分 1秒')
    expect(formatDurationText(3661, units)).toBe('1小时 1分 1秒')
  })
})

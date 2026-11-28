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
import { describe, expect, it } from 'vitest'

import { toIntlLocale } from '@/i18n/languages'
import { formatBytes } from '@/lib/format'

describe('formatBytes', () => {
  it.each([
    ['en', '1.2 KB'],
    ['zhCN', '1.2 KB'],
    ['zhTW', '1.2 KB'],
    ['fr', '1,2 KB'],
    ['ru', '1,2 KB'],
    ['ja', '1.2 KB'],
    ['vi', '1,2 KB'],
  ])('formats storage sizes for %s', (language, expected) => {
    expect(formatBytes(1234, toIntlLocale(language))).toBe(expected)
  })

  it('uses the runtime locale for an invalid interface language', () => {
    expect(toIntlLocale('invalid_locale_!')).toBeUndefined()
    expect(formatBytes(500, toIntlLocale('invalid_locale_!'))).toBe('500 B')
  })
})

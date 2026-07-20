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
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type { RankingPeriod } from '../types'

const PERIODS: { id: RankingPeriod; labelKey: string }[] = [
  { id: 'today', labelKey: 'Today' },
  { id: 'week', labelKey: 'Week' },
  { id: 'month', labelKey: 'Month' },
  { id: 'year', labelKey: 'Year' },
]

type RankingsHeroProps = {
  period: RankingPeriod
  onPeriodChange: (period: RankingPeriod) => void
}

/**
 * Hero strip for the rankings page. Intentionally minimal — title +
 * subtitle + period tabs only.
 */
export function RankingsHero(props: RankingsHeroProps) {
  const { t } = useTranslation()

  return (
    <section className='relative -mx-3 overflow-hidden border-b border-white/12 px-5 pt-10 pb-8 sm:-mx-6 sm:px-8 sm:pt-14 sm:pb-10 xl:-mx-8 xl:px-12'>
      <div
        aria-hidden
        className='pointer-events-none absolute inset-0 opacity-80'
        style={{
          background:
            'radial-gradient(circle at 78% 18%, rgba(216,255,62,0.13), transparent 34%), linear-gradient(120deg, transparent 0 58%, rgba(255,255,255,0.06) 58% 58.2%, transparent 58.2% 100%)',
        }}
      />
      <div className='relative'>
        <p className='mb-5 text-[11px] font-semibold tracking-[0.18em] text-[#d8ff3e] uppercase'>
          {t('Usage')}
        </p>
        <h1 className='max-w-4xl text-[clamp(3.25rem,8vw,7rem)] leading-[0.9] font-bold tracking-[-0.07em]'>
          {t('Rankings')}
        </h1>
        <p className='mt-6 max-w-2xl text-sm leading-relaxed text-white/55 sm:text-base'>
          {t(
            'Discover the most-used models and rising vendors on the platform, updated from live usage data.'
          )}
        </p>
      </div>

      {/* Underline tabs for period — clean and unobtrusive. */}
      <div
        role='tablist'
        aria-label={t('Period')}
        className='relative mt-10 flex items-center border-b border-white/15'
      >
        {PERIODS.map((p) => {
          const isActive = props.period === p.id
          return (
            <button
              key={p.id}
              role='tab'
              type='button'
              aria-selected={isActive}
              onClick={() => props.onPeriodChange(p.id)}
              className={cn(
                'relative -mb-px px-3 py-2 text-sm font-medium transition-colors focus-visible:ring-2 focus-visible:ring-[#d8ff3e]/50 focus-visible:outline-none',
                isActive ? 'text-[#d8ff3e]' : 'text-white/40 hover:text-white'
              )}
            >
              {t(p.labelKey)}
              <span
                aria-hidden
                className={cn(
                  'absolute inset-x-3 -bottom-px h-[2px] bg-[#d8ff3e] transition-opacity',
                  isActive ? 'opacity-100' : 'opacity-0'
                )}
              />
            </button>
          )
        })}
      </div>
    </section>
  )
}

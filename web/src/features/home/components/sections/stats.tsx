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
import { gsap } from 'gsap'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

interface CounterProps {
  end: number
  suffix?: string
  prefix?: string
  duration?: number
  decimals?: number
}

function Counter(props: CounterProps) {
  const { end, suffix = '', prefix = '', duration = 1600, decimals = 0 } = props
  const ref = useRef<HTMLSpanElement>(null)
  const startedRef = useRef(false)

  useEffect(() => {
    const el = ref.current
    if (!el) return
    const media = gsap.matchMedia()

    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting && !startedRef.current) {
          startedRef.current = true
          media.add(
            {
              motion: '(prefers-reduced-motion: no-preference)',
              reduced: '(prefers-reduced-motion: reduce)',
            },
            (context) => {
              const value = { current: 0 }
              const formatValue = (number: number) =>
                decimals > 0
                  ? number.toFixed(decimals)
                  : Math.round(number).toLocaleString()

              if (context.conditions?.reduced) {
                el.textContent = `${prefix}${formatValue(end)}${suffix}`
                return
              }

              gsap.to(value, {
                current: end,
                duration: duration / 1000,
                ease: 'power3.out',
                onUpdate: () => {
                  el.textContent = `${prefix}${formatValue(value.current)}${suffix}`
                },
              })
            }
          )
          observer.unobserve(el)
        }
      },
      { threshold: 0.5 }
    )

    observer.observe(el)
    return () => {
      observer.disconnect()
      media.revert()
    }
  }, [decimals, duration, end, prefix, suffix])

  return (
    <span ref={ref} className='tabular-nums'>
      {prefix}0{suffix}
    </span>
  )
}

interface StatsProps {
  className?: string
}

interface StatItem {
  end: number
  suffix: string
  label: string
  decimals?: number
}

export function Stats(_props: StatsProps) {
  const { t } = useTranslation()

  const stats: StatItem[] = [
    { end: 50, suffix: '+', label: t('upstream services integrated') },
    { end: 100, suffix: '+', label: t('model billing support') },
    { end: 50, suffix: '+', label: t('compatible API routes') },
    { end: 10, suffix: '+', label: t('scheduling controls') },
  ]

  return (
    <div className='relative z-10 border-y border-white/10 bg-[#050507] text-white'>
      <div className='mx-auto grid max-w-[1400px] gap-8 px-6 py-10 md:grid-cols-[220px_minmax(0,1fr)] md:px-8 md:py-14'>
        <div className='flex items-start gap-3 text-xs font-semibold tracking-[0.18em] text-white/40 uppercase'>
          <span className='mt-1 size-2 bg-[#d8ff3e]' />
          {t('Overview')}
        </div>
        <div className='grid grid-cols-2 gap-8 md:grid-cols-4 md:gap-12'>
          {stats.map((s) => (
            <div
              key={s.label}
              className='flex flex-col items-start border-l border-white/15 pl-4 text-left'
            >
              <span className='text-3xl font-bold tracking-[-0.06em] md:text-5xl'>
                <Counter end={s.end} suffix={s.suffix} decimals={s.decimals} />
              </span>
              <span className='mt-2 text-xs leading-relaxed text-white/40'>
                {s.label}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

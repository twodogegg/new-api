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
import { Activity, Code2, Gauge, Image, Shield, Video } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useGsapReveal } from '@/hooks/use-gsap-reveal'

interface FeaturesProps {
  className?: string
}

export function Features(_props: FeaturesProps) {
  const { t } = useTranslation()
  const sectionRef = useGsapReveal<HTMLElement>()

  const features = [
    {
      id: 'protocols',
      title: t('Policy before provider'),
      desc: t(
        'Choose routes by latency, capability, budget, and availability.'
      ),
      icon: Code2,
    },
    {
      id: 'secure',
      title: t('Failover without drama'),
      desc: t('Move requests across providers before users notice a failure.'),
      icon: Shield,
    },
    {
      id: 'performance',
      title: t('Cost visible per request'),
      desc: t(
        'Trace text, image, and video spend to the request that created it.'
      ),
      icon: Gauge,
    },
    {
      id: 'observability',
      title: t('One contract for every modality'),
      desc: t(
        'Keep one integration while models and media formats keep changing.'
      ),
      icon: Activity,
    },
  ]

  return (
    <section
      ref={sectionRef}
      className='relative z-10 bg-[#050507] px-6 py-24 text-white md:py-32'
    >
      <div className='mx-auto max-w-6xl'>
        <div data-gsap-reveal className='mb-14 max-w-2xl'>
          <h2 className='text-4xl leading-[0.95] font-semibold tracking-[-0.055em] md:text-7xl'>
            {t('A gateway should make decisions, not just forward traffic.')}
          </h2>
          <p className='mt-5 max-w-xl text-base leading-relaxed text-white/50'>
            {t(
              'The model layer changes every week. Your product contract should not.'
            )}
          </p>
        </div>

        <div className='grid gap-4 lg:grid-cols-[1.35fr_0.65fr]'>
          <div
            data-gsap-reveal
            className='relative min-h-[460px] overflow-hidden border border-white/15 bg-black p-6 md:p-8'
          >
            <img
              src='https://images.unsplash.com/photo-1558494949-ef010cbdcc31?auto=format&fit=crop&w=1600&q=86'
              alt={t('AI gateway infrastructure')}
              className='absolute inset-0 size-full object-cover grayscale'
              loading='lazy'
            />
            <div className='absolute inset-0 bg-[linear-gradient(0deg,rgba(5,5,7,0.94),rgba(5,5,7,0.18)_70%)]' />
            <div className='relative flex items-start justify-between gap-6'>
              <div>
                <h3 className='text-xl font-semibold tracking-tight'>
                  {t('Billing is part of routing')}
                </h3>
                <p className='mt-2 max-w-md text-sm leading-relaxed text-white/55'>
                  {t(
                    'Price, resolution, duration, and quality become routing signals.'
                  )}
                </p>
              </div>
              <div className='flex size-11 items-center justify-center bg-[#d8ff3e] text-black'>
                <Activity className='size-5' strokeWidth={1.8} />
              </div>
            </div>

            <div className='relative mt-52 grid gap-3 sm:grid-cols-3'>
              {[
                { icon: Code2, label: t('Text'), unit: '/1M tokens' },
                { icon: Image, label: t('Image'), unit: `/${t('image')}` },
                { icon: Video, label: t('Video'), unit: `/${t('sec')}` },
              ].map((item) => {
                const Icon = item.icon
                return (
                  <div
                    key={item.label}
                    className='border border-white/15 bg-black/65 p-4 backdrop-blur-md'
                  >
                    <Icon className='size-4 text-[#d8ff3e]' strokeWidth={1.8} />
                    <div className='mt-5 text-sm font-semibold'>
                      {item.label}
                    </div>
                    <div className='mt-1 font-mono text-xs text-white/45'>
                      {item.unit}
                    </div>
                  </div>
                )
              })}
            </div>
          </div>

          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-1'>
            {features.map((feature) => {
              const Icon = feature.icon
              return (
                <div
                  key={feature.id}
                  data-gsap-reveal
                  className='border border-white/15 bg-white/[0.035] p-5 transition-colors hover:border-[#d8ff3e]/50 hover:bg-white/[0.06]'
                >
                  <Icon className='size-5 text-[#d8ff3e]' strokeWidth={1.7} />
                  <h3 className='mt-5 text-sm font-semibold'>
                    {feature.title}
                  </h3>
                  <p className='mt-2 text-sm leading-relaxed text-white/45'>
                    {feature.desc}
                  </p>
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </section>
  )
}

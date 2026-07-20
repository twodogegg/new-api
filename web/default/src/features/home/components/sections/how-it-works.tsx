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
import { BarChart3, Settings, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useGsapReveal } from '@/hooks/use-gsap-reveal'

export function HowItWorks() {
  const { t } = useTranslation()
  const sectionRef = useGsapReveal<HTMLElement>()

  const steps = [
    {
      title: t('Declare the policy'),
      desc: t(
        'Set the model rules, fallback order, budgets, and access boundary.'
      ),
      icon: <Settings className='size-6' strokeWidth={1.5} />,
    },
    {
      title: t('Open one contract'),
      desc: t('Point your product at one stable endpoint and keep shipping.'),
      icon: <Zap className='size-6' strokeWidth={1.5} />,
    },
    {
      title: t('Watch the signal'),
      desc: t(
        'See latency, spend, and provider health before they become incidents.'
      ),
      icon: <BarChart3 className='size-6' strokeWidth={1.5} />,
    },
  ]

  return (
    <section
      ref={sectionRef}
      className='relative z-10 border-t border-white/10 bg-[#050507] px-6 py-24 text-white md:py-32'
    >
      <div className='mx-auto grid max-w-6xl gap-12 lg:grid-cols-[0.8fr_1.2fr] lg:gap-20'>
        <div data-gsap-reveal className='max-w-md'>
          <h2 className='text-4xl leading-[0.95] font-semibold tracking-[-0.055em] md:text-6xl'>
            {t('From intent to signal in three moves.')}
          </h2>
          <p className='mt-5 text-base leading-relaxed text-white/50'>
            {t('Make the infrastructure legible to the people who operate it.')}
          </p>
        </div>

        <div className='relative'>
          <div
            aria-hidden='true'
            className='absolute top-7 bottom-7 left-5 w-px bg-white/15'
          />
          <div className='space-y-8'>
            {steps.map((step) => (
              <div
                key={step.title}
                data-gsap-reveal
                className='relative grid grid-cols-[42px_minmax(0,1fr)] gap-5'
              >
                <div className='z-10 flex size-10 items-center justify-center border border-[#d8ff3e]/50 bg-[#d8ff3e] text-black'>
                  {step.icon}
                </div>
                <div className='border border-white/15 bg-white/[0.035] p-5'>
                  <h3 className='text-base font-semibold'>{step.title}</h3>
                  <p className='mt-2 max-w-xl text-sm leading-relaxed text-white/45'>
                    {step.desc}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  )
}

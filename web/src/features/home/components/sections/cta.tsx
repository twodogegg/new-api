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
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useGsapReveal } from '@/hooks/use-gsap-reveal'

interface CTAProps {
  className?: string
  isAuthenticated?: boolean
}

export function CTA(props: CTAProps) {
  const { t } = useTranslation()
  const sectionRef = useGsapReveal<HTMLElement>()

  if (props.isAuthenticated) {
    return null
  }

  return (
    <section
      ref={sectionRef}
      className='relative z-10 overflow-hidden bg-[#050507] px-6 py-24 text-white md:py-32'
    >
      <div
        data-gsap-reveal
        className='mx-auto max-w-6xl overflow-hidden border border-[#d8ff3e]/40 bg-[#d8ff3e] px-6 py-14 text-black md:px-14 md:py-16'
      >
        <div className='grid items-end gap-8 md:grid-cols-[1fr_auto]'>
          <div>
            <h2 className='max-w-2xl text-4xl leading-[0.95] font-semibold tracking-[-0.055em] md:text-7xl'>
              {t('Make the model layer disappear.')}
            </h2>
            <p className='mt-5 max-w-xl text-sm leading-relaxed text-black/65 md:text-base'>
              {t(
                'Give product teams one contract, operators one control room, and every request a reason.'
              )}
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-3 md:justify-end'>
            <Button
              className='group h-12 rounded-none bg-black px-6 text-white hover:bg-black/80'
              render={<Link to='/sign-up' />}
            >
              {t('Get Started')}
              <ArrowRight className='ml-1 size-3.5 transition-transform duration-200 group-hover:translate-x-0.5' />
            </Button>
            <Button
              variant='outline'
              className='h-12 rounded-none border-black/30 px-6 text-black hover:border-black hover:bg-black/10'
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')}
            </Button>
          </div>
        </div>
      </div>
    </section>
  )
}

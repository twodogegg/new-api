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

export function useGsapReveal<T extends HTMLElement>(
  revealKey?: string | number
) {
  const ref = useRef<T>(null)

  useEffect(() => {
    if (!ref.current) return

    const media = gsap.matchMedia()
    media.add(
      {
        motion: '(prefers-reduced-motion: no-preference)',
        reduced: '(prefers-reduced-motion: reduce)',
      },
      (context) => {
        const items = gsap.utils.toArray<HTMLElement>(
          '[data-gsap-reveal]:not([data-gsap-reveal="visual"])',
          ref.current
        )
        const visuals = gsap.utils.toArray<HTMLElement>(
          '[data-gsap-reveal="visual"]',
          ref.current
        )

        if (context.conditions?.reduced) {
          gsap.set([...items, ...visuals], {
            autoAlpha: 1,
            clearProps: 'transform',
          })
          return
        }

        const timeline = gsap.timeline()
        timeline.fromTo(
          items,
          { autoAlpha: 0, y: 36 },
          {
            autoAlpha: 1,
            y: 0,
            duration: 0.82,
            stagger: 0.09,
            ease: 'power3.out',
            clearProps: 'transform,opacity,visibility',
          }
        )
        timeline.fromTo(
          visuals,
          { autoAlpha: 0, y: 44, scale: 0.94, rotationX: 5 },
          {
            autoAlpha: 1,
            y: 0,
            scale: 1,
            rotationX: 0,
            duration: 1.05,
            ease: 'power3.out',
            clearProps: 'transform,opacity,visibility',
          },
          0.12
        )
      },
      ref
    )

    return () => media.revert()
  }, [revealKey])

  return ref
}

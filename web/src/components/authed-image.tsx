/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import { useEffect, useRef, useState, type ReactNode } from 'react'

import { api } from '@/lib/api'

interface AuthedImageProps {
  /** API path of the image; loaded through the authenticated axios client. */
  src: string
  alt: string
  className?: string
  /** Rendered until the image loads, or if loading fails. */
  placeholder?: ReactNode
  /** When set, the loaded image links to itself in a new tab. */
  openInNewTab?: boolean
}

// Dashboard auth travels in an Authorization header, which plain <img> tags
// cannot send. This component fetches the image through the authenticated
// axios client and renders the bytes via an object URL, requesting them only
// once the element scrolls near the viewport.
export function AuthedImage(props: AuthedImageProps) {
  const [visible, setVisible] = useState(false)
  const [objectUrl, setObjectUrl] = useState<string | null>(null)
  const ref = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const el = ref.current
    if (!el || typeof IntersectionObserver === 'undefined') {
      setVisible(true)
      return
    }
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          setVisible(true)
          observer.disconnect()
        }
      },
      { rootMargin: '200px' }
    )
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    if (!visible) return
    let revoked: string | null = null
    let cancelled = false
    setObjectUrl(null)
    api
      .get<Blob>(props.src, {
        responseType: 'blob',
        skipBusinessError: true,
        skipErrorHandler: true,
      })
      .then((res) => {
        if (cancelled) return
        const blob = res.data
        if (/^(application\/(json|xml)|text\/)/.test(blob.type || '')) {
          return
        }
        const url = URL.createObjectURL(blob)
        revoked = url
        setObjectUrl(url)
      })
      .catch(() => {})
    return () => {
      cancelled = true
      if (revoked) URL.revokeObjectURL(revoked)
    }
  }, [visible, props.src])

  const image = objectUrl ? (
    <img src={objectUrl} alt={props.alt} className={props.className} decoding='async' />
  ) : (
    props.placeholder ?? null
  )

  return (
    <div ref={ref}>
      {objectUrl && props.openInNewTab ? (
        <a href={objectUrl} target='_blank' rel='noreferrer'>
          {image}
        </a>
      ) : (
        image
      )}
    </div>
  )
}

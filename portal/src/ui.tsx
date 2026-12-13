import { useState, useRef, useEffect, type ReactNode } from 'react'
import { ArrowRight, Check, Copy, X } from 'lucide-react'
import { sites } from './shared'

// Local development serves both hosts on a single origin.
const local =
  typeof window !== 'undefined' && !['subsrelay.com', 'portal.subsrelay.com'].includes(location.hostname)
export const portal = (path = '/sign-up') => (local ? '' : sites.portal) + path
export const web = (path = '/') => (local ? '' : sites.web) + path
export function Brand() {
  return (
    <a className="brand" href={web()}>
      <img src="/brand/mark.svg" width="34" height="34" alt="" />
      SubsRelay
    </a>
  )
}
export function Start({ label = 'Get started free', plan = 'free' }: { label?: string; plan?: string }) {
  return (
    <a className="button primary" href={portal('/sign-up' + (plan === 'free' ? '' : '?plan=' + plan))}>
      {label} <ArrowRight size={18} />
    </a>
  )
}
export function CopyButton({ value, label = 'Copy command' }: { value: string; label?: string }) {
  const [status, set] = useState('')
  useEffect(() => {
    if (status) {
      const id = setTimeout(() => set(''), 2300)
      return () => clearTimeout(id)
    }
  }, [status])
  return (
    <button
      className="copy"
      type="button"
      title={label}
      aria-label={label}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value)
          set('Copied')
        } catch {
          set('Select and copy manually')
        }
      }}
    >
      {status === 'Copied' ? <Check size={17} /> : <Copy size={17} />}
      <span role="status">{status}</span>
    </button>
  )
}
export function Modal({ title, children, close }: { title: string; children: ReactNode; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const node = ref.current!
    node.showModal()
    return () => node.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby="dialogtitle"
      onCancel={close}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="dialog-body">
        <button aria-label="Close" type="button" className="icon dismiss" onClick={close}>
          <X />
        </button>
        <h2 id="dialogtitle">{title}</h2>
        {children}
      </div>
    </dialog>
  )
}
export function Alert({ error = '', notice = '' }: { error?: string; notice?: string }) {
  return (
    <>
      {error && (
        <div className="alert bad" role="alert">
          {error}
        </div>
      )}
      {notice && (
        <div className="alert" role="status">
          {notice}
        </div>
      )}
    </>
  )
}

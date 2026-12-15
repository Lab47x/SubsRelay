import { useMemo } from 'react'
import { encode } from 'uqr'

// The address an authenticator app reads from the setup QR code (Google's Key Uri Format, the same
// one Better Auth's createOTP().url() builds). The portal checks SHA-1 codes of six digits that
// change every 30 seconds, which is what apps assume, so the URI says only digits and period.
export function otpauthUri(secret: string, account: string) {
  const query = new URLSearchParams({ secret, issuer: 'SubsRelay', digits: '6', period: '30' })
  return `otpauth://totp/SubsRelay:${encodeURIComponent(account)}?${query}`
}

// The four light modules around a QR code that scanners need to find its edges.
const quiet = 4

// A QR code as one SVG path, one rectangle per run of dark modules in a row. It is made in the
// browser, so the setup secret it carries never goes to another service.
export function qrPath(text: string) {
  const { data, size } = encode(text, { ecc: 'M', border: quiet })
  let d = ''
  data.forEach((row, y) => {
    for (let x = 0; x < size; x++) {
      if (!row[x]) continue
      let run = 1
      while (row[x + run]) run++
      d += `M${x} ${y}h${run}v1h-${run}z`
      x += run - 1
    }
  })
  return { d, size }
}

// Dark on white in both themes (--qr-ink, --qr-paper): some scanners can't read a code inverted.
export function QrCode({ text, label }: { text: string; label: string }) {
  const { d, size } = useMemo(() => qrPath(text), [text])
  return (
    <svg
      className="qr"
      role="img"
      aria-label={label}
      viewBox={`0 0 ${size} ${size}`}
      shapeRendering="crispEdges"
    >
      <rect width={size} height={size} />
      <path d={d} />
    </svg>
  )
}

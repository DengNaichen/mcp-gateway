import { t } from '../../core/i18n.js'
import type { PulseBucket } from './model.js'

export function formatPulseBucket(b: PulseBucket) {
  const hm = (iso: string) => {
    const d = new Date(iso)
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  }
  const slot = `${hm(b.start)}–${hm(b.end)}`
  if (!b.total) return slot + t('overview.pulse.bucket_no_requests')
  if (b.success === b.total) return t('overview.pulse.bucket_all_ok', slot, b.total)
  return t('overview.pulse.bucket_stats', slot, b.total, b.success, b.error)
    + (b.pending ? t('overview.pulse.pending', b.pending) : '')
    + (b.no_match + b.needs_context ? t('overview.pulse.unmatched', b.no_match + b.needs_context) : '')
}

import { eventColors } from '../../../shared/ui/palette'

/**
 * Palette index of a service's records (calendar spec «Колір запису за
 * послугою»): FNV-1a of the service id, so a service keeps its colour on every
 * device and after a reload without storing anything.
 */
export function serviceColor(serviceId: string): number {
  let h = 0x811c9dc5
  for (let i = 0; i < serviceId.length; i++) {
    h ^= serviceId.charCodeAt(i)
    h = Math.imul(h, 0x01000193) >>> 0
  }
  return h % eventColors.length
}

import { describe, expect, it } from 'vitest'
import { FRONTEND_SERVICE_NAME, frontendResourceAttributes } from '../telemetryResource'

describe('frontendResourceAttributes', () => {
  it('uses the build version as service.version', () => {
    expect(frontendResourceAttributes(' v0.9.2-3-gabc1234 ')).toEqual({
      'service.name': FRONTEND_SERVICE_NAME,
      'service.version': 'v0.9.2-3-gabc1234',
    })
  })

  it('falls back to dev without a version', () => {
    expect(frontendResourceAttributes(undefined)['service.version']).toBe('dev')
    expect(frontendResourceAttributes('  ')['service.version']).toBe('dev')
  })
})

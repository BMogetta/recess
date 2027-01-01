import { SeverityNumber } from '@opentelemetry/api'
import { InMemoryLogRecordExporter, LoggerProvider } from '@opentelemetry/sdk-logs'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { bridgeConsole, createLogProcessor, emitScrubbedError } from '../telemetryLogs'

const ID = '0b6f8a0e-1c2d-4e5f-8a9b-0c1d2e3f4a5b'

function setup() {
  const exporter = new InMemoryLogRecordExporter()
  const exportSpy = vi.spyOn(exporter, 'export')
  const provider = new LoggerProvider({ processors: [createLogProcessor(exporter)] })
  return { exporter, exportSpy, provider, logger: provider.getLogger('test') }
}

afterEach(() => {
  vi.useRealTimers()
})

describe('browser log pipeline', () => {
  it('sends console records in one batch, not one request per line', async () => {
    vi.useFakeTimers()
    const { exporter, exportSpy, provider, logger } = setup()
    const target = { error: vi.fn(), warn: vi.fn() }
    bridgeConsole(target as unknown as Console, logger)

    target.error('first', { body: 'secret' })
    target.warn(`player ${ID} missing`)
    target.error('third')

    expect(exportSpy).not.toHaveBeenCalled()
    await provider.forceFlush()

    expect(exportSpy).toHaveBeenCalledTimes(1)
    const records = exporter.getFinishedLogRecords()
    expect(records.map(r => r.body)).toEqual(['first [Object]', 'player <uuid> missing', 'third'])
    expect(records.map(r => r.severityNumber)).toEqual([
      SeverityNumber.ERROR,
      SeverityNumber.WARN,
      SeverityNumber.ERROR,
    ])
    await provider.shutdown()
  })

  it('still prints to the original console', () => {
    const { logger } = setup()
    const error = vi.fn()
    const warn = vi.fn()
    const target = { error, warn }
    bridgeConsole(target as unknown as Console, logger)

    const payload = { a: 1 }
    target.error('x', payload)
    target.warn('y')
    expect(error).toHaveBeenCalledWith('x', payload)
    expect(warn).toHaveBeenCalledWith('y')
  })

  it('scrubs window error messages and attributes', async () => {
    const { exporter, provider, logger } = setup()
    emitScrubbedError(logger, `cannot load ${ID} for bo@example.com`, {
      'error.source': `https://example.com/rooms/${ID}`,
    })
    await provider.forceFlush()

    const [record] = exporter.getFinishedLogRecords()
    expect(record.body).toBe('cannot load <uuid> for <email>')
    expect(record.attributes).toEqual({
      'app.source': 'window',
      'error.source': 'https://example.com/rooms/<uuid>',
    })
    await provider.shutdown()
  })
})

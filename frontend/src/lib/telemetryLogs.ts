import { type Logger, SeverityNumber } from '@opentelemetry/api'
import { BatchLogRecordProcessor, type LogRecordExporter } from '@opentelemetry/sdk-logs'
import {
  consoleBody,
  MAX_BODY_LENGTH,
  scrubAttributes,
  scrubText,
  truncate,
} from './telemetryScrub'

/**
 * The log processor of the browser telemetry: records are queued and sent
 * in batches (every few seconds, or when a batch fills, or when the page is
 * hidden), never one request per console line.
 */
export function createLogProcessor(exporter: LogRecordExporter): BatchLogRecordProcessor {
  return new BatchLogRecordProcessor({
    exporter,
    scheduledDelayMillis: 5000,
    maxExportBatchSize: 50,
    maxQueueSize: 500,
  })
}

/** Emits an ERROR record with a scrubbed message and attributes. */
export function emitScrubbedError(
  logger: Logger,
  message: string,
  attrs: Record<string, string>,
): void {
  logger.emit({
    severityNumber: SeverityNumber.ERROR,
    severityText: 'ERROR',
    body: truncate(scrubText(message), MAX_BODY_LENGTH),
    attributes: scrubAttributes({ 'app.source': 'window', ...attrs }),
  })
}

type ConsoleLike = Pick<Console, 'error' | 'warn'>

/**
 * Wraps console.error and console.warn so each call still prints and is
 * also emitted as a log record whose body is consoleBody(args).
 */
export function bridgeConsole(target: ConsoleLike, logger: Logger): void {
  const originalError = target.error.bind(target)
  const originalWarn = target.warn.bind(target)

  target.error = (...args: unknown[]) => {
    originalError(...args)
    logger.emit({
      severityNumber: SeverityNumber.ERROR,
      severityText: 'ERROR',
      body: consoleBody(args),
      attributes: { 'app.source': 'console' },
    })
  }

  target.warn = (...args: unknown[]) => {
    originalWarn(...args)
    logger.emit({
      severityNumber: SeverityNumber.WARN,
      severityText: 'WARN',
      body: consoleBody(args),
      attributes: { 'app.source': 'console' },
    })
  }
}

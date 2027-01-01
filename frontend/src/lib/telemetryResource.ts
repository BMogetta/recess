import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from '@opentelemetry/semantic-conventions'

/** OTel service name of the browser app. */
export const FRONTEND_SERVICE_NAME = 'recess-frontend'

/**
 * Resource attributes of the browser telemetry: the service name and the
 * build's VITE_APP_VERSION as service.version (`dev` when the build has
 * none), so traces, metrics and logs say which release sent them.
 */
export function frontendResourceAttributes(rawVersion: string | undefined): Record<string, string> {
  return {
    [ATTR_SERVICE_NAME]: FRONTEND_SERVICE_NAME,
    [ATTR_SERVICE_VERSION]: rawVersion?.trim() || 'dev',
  }
}

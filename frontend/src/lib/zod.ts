// biome-ignore lint/style/noRestrictedImports: the one module that loads zod
import { z } from 'zod'

// The CSP has no 'unsafe-eval'. Without jitless, every z.object() probes
// `new Function` when it is created, to pick a compiled fast path; the probe's
// error is caught, but the browser still reports a CSP violation for it.
// Schemas are built at module load, so the setting must run before any of
// them: every module imports z from here, never from 'zod' (Biome
// noRestrictedImports).
z.config({ jitless: true })

export { z }

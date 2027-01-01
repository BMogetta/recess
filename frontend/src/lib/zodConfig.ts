import { z } from 'zod'

// The CSP has no 'unsafe-eval'. Without jitless, zod probes `new Function`
// on the first object parse to pick its compiled fast path; the probe's
// error is caught, but the browser still reports a CSP violation for it.
z.config({ jitless: true })

package config

// ProfilingConfig says whether a service serves net/http/pprof and where.
// The listener is internal only: no Traefik route and no published Compose
// port reach it, so only an in-cluster profiler (Pyroscope) scrapes it.
type ProfilingConfig struct {
	Enabled bool
	Addr    string
}

// LoadProfiling reads PPROF_ENABLED (default true) and PPROF_ADDR (default
// defaultAddr). Services pass a loopback address ("127.0.0.1:6081"), so pprof
// is reachable from inside the container only; a deployment that runs a
// profiler sets PPROF_ADDR=:6081 together with a network policy that lets
// only the profiler reach the port.
func LoadProfiling(defaultAddr string) ProfilingConfig {
	return ProfilingConfig{
		Enabled: EnvBool("PPROF_ENABLED", true),
		Addr:    Env("PPROF_ADDR", defaultAddr),
	}
}

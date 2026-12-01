//go:build linux

package environment

// ProgressFunc receives one short, human-readable status line (Korean, no
// timestamp: the caller adds its own prefix). It may be called from several
// goroutines; the Manager serializes the calls.
type ProgressFunc func(msg string)

// WithProgress reports long phases (cluster creation, image preparation,
// platform components, doctor probes) to f. A nil f reports nothing.
func WithProgress(f ProgressFunc) Option { return func(m *Manager) { m.onProgress = f } }

// progress is a no-op without a progress function.
func (m *Manager) progress(msg string) {
	if m.onProgress == nil {
		return
	}
	m.progressMu.Lock()
	defer m.progressMu.Unlock()
	m.onProgress(msg)
}

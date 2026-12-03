package app

// reportLimiter limita la cantidad de reportes PDF generados a la vez.
type reportLimiter struct{ slots chan struct{} }

func newReportLimiter(n int) *reportLimiter { return &reportLimiter{slots: make(chan struct{}, n)} }

// TryAcquire reserva un lugar sin esperar. Devuelve false si están todos ocupados.
func (l *reportLimiter) TryAcquire() bool {
	select {
	case l.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

// Release libera un lugar reservado.
func (l *reportLimiter) Release() { <-l.slots }

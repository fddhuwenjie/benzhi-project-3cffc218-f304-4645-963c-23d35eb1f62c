package application

import "sync"

type CaseLocker struct{ mu sync.Mutex }

func (l *CaseLocker) Lock() func() { l.mu.Lock(); return l.mu.Unlock }

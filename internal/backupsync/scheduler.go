package backupsync

import (
	"context"
	"time"
)

// StartScheduler runs automatic sync while the app is open. It checks every
// minute and only syncs when Cloud Sync is enabled, automatic sync is on and
// the provider and Sync Key are configured.
func (s *Service) StartScheduler() {
	s.schedOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(autoSyncInterval)
			defer ticker.Stop()
			for {
				select {
				case <-s.schedStop:
					return
				case <-ticker.C:
					s.runScheduled()
				}
			}
		}()
	})
}

// StopScheduler stops the background scheduler.
func (s *Service) StopScheduler() {
	s.stopOnce.Do(func() {
		close(s.schedStop)
	})
}

func (s *Service) runScheduled() {
	if !s.enabled() || !s.autoSync() || !s.providerConfigured() {
		return
	}
	key, err := s.storedSyncKey()
	if err != nil || key == "" {
		return
	}
	if !s.syncMu.TryLock() {
		return
	}
	defer s.syncMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	_, _ = s.runSyncLocked(ctx)
}

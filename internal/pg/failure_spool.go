package pg

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"eoi/internal/eep"
)

// failureSpoolRecord is the durable local fallback for failure audit records
// that could not be written to PostgreSQL. Replay uses the original request
// and cause so the normal failure-session and audit transaction is retried.
type failureSpoolRecord struct {
	TenantID string      `json:"tenant_id"`
	Request  eep.Request `json:"request"`
	Cause    string      `json:"cause"`
	At       time.Time   `json:"at"`
}

func logFailureAuditFallback(req eep.Request, cause error, writeErr error) {
	log.Printf("failure audit fallback spool tenant=%s request=%s cause=%v write_error=%v",
		req.TenantID, req.ID, cause, writeErr)
}

func (s *Service) spoolFailure(req eep.Request, cause error, writeErr error) {
	if strings.TrimSpace(s.failureSpool) == "" {
		return
	}
	record := failureSpoolRecord{
		TenantID: req.TenantID,
		Request:  req,
		Cause:    cause.Error(),
		At:       time.Now().UTC(),
	}
	raw, err := json.Marshal(record)
	if err != nil {
		log.Printf("failure audit spool marshal tenant=%s request=%s: %v", req.TenantID, req.ID, err)
		return
	}
	s.spoolMu.Lock()
	defer s.spoolMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.failureSpool), 0o755); err != nil {
		log.Printf("failure audit spool mkdir %s: %v", s.failureSpool, err)
		return
	}
	f, err := os.OpenFile(s.failureSpool, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("failure audit spool open %s: %v", s.failureSpool, err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		log.Printf("failure audit spool write %s: %v", s.failureSpool, err)
		return
	}
	log.Printf("failure audit spooled tenant=%s request=%s path=%s", req.TenantID, req.ID, s.failureSpool)
}

// ReplayFailureSpool retries every spooled failure audit, removing records
// that were durably written. Failed records remain in the spool for the next
// replay. It returns written and remaining counts.
func (s *Service) ReplayFailureSpool(ctx context.Context) (int, int, error) {
	if strings.TrimSpace(s.failureSpool) == "" {
		return 0, 0, nil
	}
	s.spoolMu.Lock()
	defer s.spoolMu.Unlock()
	data, err := os.ReadFile(s.failureSpool)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	var remaining []failureSpoolRecord
	var written int
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var record failureSpoolRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			log.Printf("failure audit spool skipped malformed line: %v", err)
			continue
		}
		req := record.Request
		if req.TenantID == "" {
			req.TenantID = record.TenantID
		}
		if err := s.writeFailureEEPSession(ctx, req, errors.New(record.Cause)); err != nil {
			log.Printf("failure audit spool replay failed tenant=%s request=%s: %v", req.TenantID, req.ID, err)
			remaining = append(remaining, record)
			continue
		}
		written++
	}
	if err := scanner.Err(); err != nil {
		return written, len(remaining), err
	}
	if len(remaining) == 0 {
		if err := os.Remove(s.failureSpool); err != nil && !errors.Is(err, os.ErrNotExist) {
			return written, 0, err
		}
		return written, 0, nil
	}
	tmp := s.failureSpool + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return written, len(remaining), err
	}
	for _, record := range remaining {
		raw, marshalErr := json.Marshal(record)
		if marshalErr != nil {
			f.Close()
			return written, len(remaining), marshalErr
		}
		if _, writeErr := f.Write(append(raw, '\n')); writeErr != nil {
			f.Close()
			return written, len(remaining), writeErr
		}
	}
	if err := f.Close(); err != nil {
		return written, len(remaining), err
	}
	if err := os.Rename(tmp, s.failureSpool); err != nil {
		return written, len(remaining), err
	}
	return written, len(remaining), nil
}

// StartFailureSpoolReplay runs one immediate replay and then retries on the
// given interval until ctx is cancelled. It is safe to leave disabled by
// passing an empty spool path or a non-positive interval.
func (s *Service) StartFailureSpoolReplay(ctx context.Context, interval time.Duration) {
	if strings.TrimSpace(s.failureSpool) == "" || interval <= 0 {
		return
	}
	go func() {
		replay := func() {
			replayCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			written, remaining, err := s.ReplayFailureSpool(replayCtx)
			if written > 0 || remaining > 0 || err != nil {
				log.Printf("failure audit spool replay written=%d remaining=%d err=%v path=%s", written, remaining, err, s.failureSpool)
			}
		}
		replay()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				replay()
			}
		}
	}()
}

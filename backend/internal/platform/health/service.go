package health

import (
	"context"
	"fmt"
	"time"
)

type Payload struct {
	Service   string    `json:"service"`
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	Version   string    `json:"version"`
}

type Service struct {
	name    string
	version string
	now     func() time.Time
	checks  []readinessCheck
}

func New(name string, version string) *Service {
	return &Service{
		name:    name,
		version: version,
		now:     time.Now,
	}
}

type readinessCheck struct {
	name  string
	check func(context.Context) error
}

func (s *Service) WithReadinessCheck(name string, check func(context.Context) error) *Service {
	if name != "" && check != nil {
		s.checks = append(s.checks, readinessCheck{name: name, check: check})
	}
	return s
}

func (s *Service) CheckReady(ctx context.Context) error {
	for _, readiness := range s.checks {
		if err := readiness.check(ctx); err != nil {
			return fmt.Errorf("%s readiness check failed: %w", readiness.name, err)
		}
	}
	return nil
}

func (s *Service) Live() Payload {
	return s.payload("live")
}

func (s *Service) Ready() Payload {
	return s.payload("ready")
}

func (s *Service) payload(status string) Payload {
	return Payload{
		Service:   s.name,
		Status:    status,
		Timestamp: s.now().UTC(),
		Version:   s.version,
	}
}

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ott8/internal/aws"
)

// MediaConnectService validates ingest flow input and exposes start/stop/delete
// operations for pipeline orchestration.

type MediaConnectService struct {
	store *aws.MediaConnectStore
}

func NewMediaConnectService(store *aws.MediaConnectStore) *MediaConnectService {
	return &MediaConnectService{store: store}
}

func (s *MediaConnectService) Apply(
	ctx context.Context,
	in aws.MediaConnectCreateInput,
) (aws.MediaConnectFlow, error) {
	if err := validateCreateInput(in); err != nil {
		return aws.MediaConnectFlow{}, err
	}

	return s.store.CreateFlow(ctx, in)
}

func (s *MediaConnectService) Status(
	ctx context.Context,
	flowARN string,
) (aws.MediaConnectFlow, error) {
	if strings.TrimSpace(flowARN) == "" {
		return aws.MediaConnectFlow{}, errors.New("flow ARN is required")
	}

	return s.store.DescribeFlow(ctx, flowARN)
}

func (s *MediaConnectService) Start(ctx context.Context, flowARN string) error {
	if strings.TrimSpace(flowARN) == "" {
		return errors.New("flow ARN is required")
	}

	return s.store.StartFlow(ctx, flowARN)
}

func (s *MediaConnectService) Stop(ctx context.Context, flowARN string) error {
	if strings.TrimSpace(flowARN) == "" {
		return errors.New("flow ARN is required")
	}

	return s.store.StopFlow(ctx, flowARN)
}

func (s *MediaConnectService) Delete(ctx context.Context, flowARN string) error {
	if strings.TrimSpace(flowARN) == "" {
		return errors.New("flow ARN is required")
	}

	return s.store.DeleteFlow(ctx, flowARN)
}

func (s *MediaConnectService) ListFlows(ctx context.Context) ([]aws.MediaConnectFlow, error) {
	return s.store.ListFlows(ctx)
}

func validateCreateInput(in aws.MediaConnectCreateInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return errors.New("flow name is required")
	}

	if strings.TrimSpace(in.AvailabilityZone) == "" {
		return errors.New("availability zone is required")
	}

	if strings.TrimSpace(in.SourceName) == "" {
		return errors.New("source name is required")
	}

	if strings.TrimSpace(in.Protocol) == "" {
		return errors.New("source protocol is required")
	}

	if strings.TrimSpace(in.WhitelistCIDR) == "" {
		return errors.New("source whitelist CIDR is required")
	}

	if in.ListenerPort < 1 || in.ListenerPort > 65535 {
		return fmt.Errorf("listener port must be between 1 and 65535, got %d", in.ListenerPort)
	}

	if in.MinLatencyMS < 0 {
		return fmt.Errorf("minimum latency must be >= 0, got %d", in.MinLatencyMS)
	}

	return nil
}

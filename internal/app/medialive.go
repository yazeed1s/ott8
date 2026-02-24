package app

import (
	"context"
	"errors"
	"strings"

	"ott8/internal/aws"

	"github.com/aws/aws-sdk-go-v2/service/medialive"
)

// MediaLiveService applies app-level validation and delegates CRUD/state calls
// to the MediaLive store.

type MediaLiveService struct {
	store *aws.MediaLiveStore
}

func NewMediaLiveService(store *aws.MediaLiveStore) *MediaLiveService {
	return &MediaLiveService{store: store}
}

func (s *MediaLiveService) ApplyInput(
	ctx context.Context,
	in aws.MediaLiveCreateInputRequest,
) (aws.MediaLiveInput, error) {
	if strings.TrimSpace(in.Name) == "" {
		return aws.MediaLiveInput{}, errors.New("input name is required")
	}

	if strings.TrimSpace(in.InputType) == "" {
		return aws.MediaLiveInput{}, errors.New("input type is required")
	}

	if strings.TrimSpace(in.NetworkLocation) == "" {
		return aws.MediaLiveInput{}, errors.New("input network location is required")
	}

	if len(in.MediaConnectFlows) == 0 {
		return aws.MediaLiveInput{}, errors.New("at least one MediaConnect flow ARN is required")
	}

	return s.store.CreateInputFromMediaConnect(ctx, in)
}

func (s *MediaLiveService) InputStatus(
	ctx context.Context,
	inputID string,
) (aws.MediaLiveInput, error) {
	if strings.TrimSpace(inputID) == "" {
		return aws.MediaLiveInput{}, errors.New("input ID is required")
	}

	return s.store.DescribeInput(ctx, inputID)
}

func (s *MediaLiveService) DeleteInput(ctx context.Context, inputID string) error {
	if strings.TrimSpace(inputID) == "" {
		return errors.New("input ID is required")
	}

	return s.store.DeleteInput(ctx, inputID)
}

func (s *MediaLiveService) ListInputs(ctx context.Context) ([]aws.MediaLiveInput, error) {
	return s.store.ListInputs(ctx)
}

func (s *MediaLiveService) ApplyChannel(
	ctx context.Context,
	req medialive.CreateChannelInput,
) (aws.MediaLiveChannel, error) {
	return s.store.CreateChannel(ctx, req)
}

func (s *MediaLiveService) ChannelStatus(
	ctx context.Context,
	channelID string,
) (aws.MediaLiveChannel, error) {
	if strings.TrimSpace(channelID) == "" {
		return aws.MediaLiveChannel{}, errors.New("channel ID is required")
	}

	return s.store.DescribeChannel(ctx, channelID)
}

func (s *MediaLiveService) StartChannel(ctx context.Context, channelID string) error {
	if strings.TrimSpace(channelID) == "" {
		return errors.New("channel ID is required")
	}

	return s.store.StartChannel(ctx, channelID)
}

func (s *MediaLiveService) StopChannel(ctx context.Context, channelID string) error {
	if strings.TrimSpace(channelID) == "" {
		return errors.New("channel ID is required")
	}

	return s.store.StopChannel(ctx, channelID)
}

func (s *MediaLiveService) DeleteChannel(ctx context.Context, channelID string) error {
	if strings.TrimSpace(channelID) == "" {
		return errors.New("channel ID is required")
	}

	return s.store.DeleteChannel(ctx, channelID)
}

func (s *MediaLiveService) ListChannels(ctx context.Context) ([]aws.MediaLiveChannel, error) {
	return s.store.ListChannels(ctx)
}

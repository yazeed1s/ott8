package app

import (
	"context"
	"errors"
	"strings"

	"ott8/internal/aws"
)

// MediaPackageService provisions and manages the channel/endpoint pair used for
// HLS packaging in the pipeline.

type MediaPackageService struct {
	store *aws.MediaPackageStore
}

func NewMediaPackageService(store *aws.MediaPackageStore) *MediaPackageService {
	return &MediaPackageService{store: store}
}

func (s *MediaPackageService) Apply(
	ctx context.Context,
	channel aws.MediaPackageCreateChannelInput,
	endpoint aws.MediaPackageCreateEndpointInput,
) (aws.MediaPackageResource, error) {
	if strings.TrimSpace(channel.ChannelID) == "" {
		return aws.MediaPackageResource{}, errors.New("channel ID is required")
	}

	if strings.TrimSpace(endpoint.EndpointID) == "" {
		return aws.MediaPackageResource{}, errors.New("endpoint ID is required")
	}

	if strings.TrimSpace(endpoint.ChannelID) == "" {
		return aws.MediaPackageResource{}, errors.New("endpoint channel ID is required")
	}

	createdChannel, err := s.store.CreateChannel(ctx, channel)
	if err != nil {
		// reuse existing resources to keep reruns idempotent.
		if !isMediaPackageAlreadyExistsError(err) {
			return aws.MediaPackageResource{}, err
		}

		createdChannel, err = s.store.DescribeChannel(ctx, channel.ChannelID)
		if err != nil {
			return aws.MediaPackageResource{}, err
		}
	}

	createdEndpoint, err := s.store.CreateHLSEndpoint(ctx, endpoint)
	if err != nil {
		// reuse existing endpoint when names collide across repeated runs.
		if !isMediaPackageAlreadyExistsError(err) {
			return aws.MediaPackageResource{}, err
		}

		createdEndpoint, err = s.store.DescribeEndpoint(ctx, endpoint.EndpointID)
		if err != nil {
			return aws.MediaPackageResource{}, err
		}
	}

	return aws.MediaPackageResource{
		Channel:  createdChannel,
		Endpoint: createdEndpoint,
	}, nil
}

func (s *MediaPackageService) Status(
	ctx context.Context,
	channelID, endpointID string,
) (aws.MediaPackageResource, error) {
	if strings.TrimSpace(channelID) == "" {
		return aws.MediaPackageResource{}, errors.New("channel ID is required")
	}

	if strings.TrimSpace(endpointID) == "" {
		return aws.MediaPackageResource{}, errors.New("endpoint ID is required")
	}

	channel, err := s.store.DescribeChannel(ctx, channelID)
	if err != nil {
		return aws.MediaPackageResource{}, err
	}

	endpoint, err := s.store.DescribeEndpoint(ctx, endpointID)
	if err != nil {
		return aws.MediaPackageResource{}, err
	}

	return aws.MediaPackageResource{
		Channel:  channel,
		Endpoint: endpoint,
	}, nil
}

func (s *MediaPackageService) Delete(ctx context.Context, channelID, endpointID string) error {
	if strings.TrimSpace(channelID) == "" {
		return errors.New("channel ID is required")
	}

	if strings.TrimSpace(endpointID) == "" {
		return errors.New("endpoint ID is required")
	}

	if err := s.store.DeleteEndpoint(ctx, endpointID); err != nil {
		return err
	}

	return s.store.DeleteChannel(ctx, channelID)
}

func (s *MediaPackageService) ListChannels(ctx context.Context) ([]aws.MediaPackageChannel, error) {
	return s.store.ListChannels(ctx)
}

func (s *MediaPackageService) ListEndpoints(
	ctx context.Context,
) ([]aws.MediaPackageEndpoint, error) {
	return s.store.ListEndpoints(ctx)
}

func (s *MediaPackageService) DeleteEndpoint(ctx context.Context, endpointID string) error {
	if strings.TrimSpace(endpointID) == "" {
		return errors.New("endpoint ID is required")
	}

	return s.store.DeleteEndpoint(ctx, endpointID)
}

func (s *MediaPackageService) DeleteChannel(ctx context.Context, channelID string) error {
	if strings.TrimSpace(channelID) == "" {
		return errors.New("channel ID is required")
	}

	return s.store.DeleteChannel(ctx, channelID)
}

func isMediaPackageAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}

	message := strings.ToLower(err.Error())
	return strings.Contains(message, "already exists")
}

package aws

import (
	"context"

	"ott8/internal/utils"

	"github.com/aws/aws-sdk-go-v2/service/mediapackage"
	"github.com/aws/aws-sdk-go-v2/service/mediapackage/types"
)

// MediaPackageStore wraps channel/endpoint CRUD and keeps endpoint HLS fields
// mapped for downstream reporting and validation.

type MediaPackageCreateChannelInput struct {
	ChannelID   string
	Description string
}

type MediaPackageCreateEndpointInput struct {
	ChannelID             string
	EndpointID            string
	Description           string
	ManifestName          string
	SegmentDurationSecond int32
	PlaylistWindowSecond  int32
}

type MediaPackageChannel struct {
	ID          string `json:"id,omitempty"`
	ARN         string `json:"arn,omitempty"`
	Description string `json:"description,omitempty"`
}

type MediaPackageEndpoint struct {
	ID                    string `json:"id,omitempty"`
	ARN                   string `json:"arn,omitempty"`
	ChannelID             string `json:"channel_id,omitempty"`
	Description           string `json:"description,omitempty"`
	URL                   string `json:"url,omitempty"`
	ManifestName          string `json:"manifest_name,omitempty"`
	SegmentDurationSecond int32  `json:"segment_duration_seconds,omitempty"`
	PlaylistWindowSecond  int32  `json:"playlist_window_seconds,omitempty"`
}

type MediaPackageResource struct {
	Channel  MediaPackageChannel  `json:"channel"`
	Endpoint MediaPackageEndpoint `json:"endpoint"`
}

type MediaPackageStore struct {
	client *mediapackage.Client
}

func NewMediaPackageStore(client *mediapackage.Client) *MediaPackageStore {
	return &MediaPackageStore{client: client}
}

func (s *MediaPackageStore) CreateChannel(
	ctx context.Context,
	in MediaPackageCreateChannelInput,
) (MediaPackageChannel, error) {
	out, err := s.client.CreateChannel(ctx, &mediapackage.CreateChannelInput{
		Id:          utils.StringValue(in.ChannelID),
		Description: utils.OptionalString(in.Description),
	})
	if err != nil {
		return MediaPackageChannel{}, err
	}

	return mapMediaPackageChannel(out), nil
}

func (s *MediaPackageStore) DescribeChannel(
	ctx context.Context,
	channelID string,
) (MediaPackageChannel, error) {
	out, err := s.client.DescribeChannel(ctx, &mediapackage.DescribeChannelInput{
		Id: utils.StringValue(channelID),
	})
	if err != nil {
		return MediaPackageChannel{}, err
	}

	return mapMediaPackageChannelFromDescribe(out), nil
}

func (s *MediaPackageStore) ListChannels(ctx context.Context) ([]MediaPackageChannel, error) {
	paginator := mediapackage.NewListChannelsPaginator(s.client, &mediapackage.ListChannelsInput{})
	channels := make([]MediaPackageChannel, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}

		for _, channel := range page.Channels {
			channels = append(channels, mapMediaPackageChannelFromList(channel))
		}
	}

	return channels, nil
}

func (s *MediaPackageStore) CreateHLSEndpoint(
	ctx context.Context,
	in MediaPackageCreateEndpointInput,
) (MediaPackageEndpoint, error) {
	out, err := s.client.CreateOriginEndpoint(ctx, &mediapackage.CreateOriginEndpointInput{
		Id:          utils.StringValue(in.EndpointID),
		ChannelId:   utils.StringValue(in.ChannelID),
		Description: utils.OptionalString(in.Description),
		ManifestName: utils.OptionalString(
			in.ManifestName,
		),
		HlsPackage: &types.HlsPackage{
			SegmentDurationSeconds: utils.OptionalInt32(in.SegmentDurationSecond),
			PlaylistWindowSeconds:  utils.OptionalInt32(in.PlaylistWindowSecond),
		},
	})
	if err != nil {
		return MediaPackageEndpoint{}, err
	}

	return mapMediaPackageEndpoint(out), nil
}

func (s *MediaPackageStore) DescribeEndpoint(
	ctx context.Context,
	endpointID string,
) (MediaPackageEndpoint, error) {
	out, err := s.client.DescribeOriginEndpoint(ctx, &mediapackage.DescribeOriginEndpointInput{
		Id: utils.StringValue(endpointID),
	})
	if err != nil {
		return MediaPackageEndpoint{}, err
	}

	return mapMediaPackageEndpointFromDescribe(out), nil
}

func (s *MediaPackageStore) ListEndpoints(ctx context.Context) ([]MediaPackageEndpoint, error) {
	paginator := mediapackage.NewListOriginEndpointsPaginator(
		s.client,
		&mediapackage.ListOriginEndpointsInput{},
	)
	endpoints := make([]MediaPackageEndpoint, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}

		for _, endpoint := range page.OriginEndpoints {
			endpoints = append(endpoints, mapMediaPackageEndpointFromList(endpoint))
		}
	}

	return endpoints, nil
}

func (s *MediaPackageStore) DeleteEndpoint(ctx context.Context, endpointID string) error {
	_, err := s.client.DeleteOriginEndpoint(ctx, &mediapackage.DeleteOriginEndpointInput{
		Id: utils.StringValue(endpointID),
	})
	return err
}

func (s *MediaPackageStore) DeleteChannel(ctx context.Context, channelID string) error {
	_, err := s.client.DeleteChannel(ctx, &mediapackage.DeleteChannelInput{
		Id: utils.StringValue(channelID),
	})
	return err
}

func mapMediaPackageChannel(out *mediapackage.CreateChannelOutput) MediaPackageChannel {
	if out == nil {
		return MediaPackageChannel{}
	}

	return MediaPackageChannel{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		Description: utils.ToString(out.Description),
	}
}

func mapMediaPackageChannelFromDescribe(
	out *mediapackage.DescribeChannelOutput,
) MediaPackageChannel {
	if out == nil {
		return MediaPackageChannel{}
	}

	return MediaPackageChannel{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		Description: utils.ToString(out.Description),
	}
}

func mapMediaPackageChannelFromList(out types.Channel) MediaPackageChannel {
	return MediaPackageChannel{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		Description: utils.ToString(out.Description),
	}
}

func mapMediaPackageEndpoint(out *mediapackage.CreateOriginEndpointOutput) MediaPackageEndpoint {
	if out == nil {
		return MediaPackageEndpoint{}
	}

	endpoint := MediaPackageEndpoint{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		ChannelID:   utils.ToString(out.ChannelId),
		Description: utils.ToString(out.Description),
		URL:         utils.ToString(out.Url),
		ManifestName: utils.ToString(
			out.ManifestName,
		),
	}

	if out.HlsPackage != nil {
		endpoint.SegmentDurationSecond = utils.ToInt32(out.HlsPackage.SegmentDurationSeconds)
		endpoint.PlaylistWindowSecond = utils.ToInt32(out.HlsPackage.PlaylistWindowSeconds)
	}

	return endpoint
}

func mapMediaPackageEndpointFromDescribe(
	out *mediapackage.DescribeOriginEndpointOutput,
) MediaPackageEndpoint {
	if out == nil {
		return MediaPackageEndpoint{}
	}

	endpoint := MediaPackageEndpoint{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		ChannelID:   utils.ToString(out.ChannelId),
		Description: utils.ToString(out.Description),
		URL:         utils.ToString(out.Url),
		ManifestName: utils.ToString(
			out.ManifestName,
		),
	}

	if out.HlsPackage != nil {
		endpoint.SegmentDurationSecond = utils.ToInt32(out.HlsPackage.SegmentDurationSeconds)
		endpoint.PlaylistWindowSecond = utils.ToInt32(out.HlsPackage.PlaylistWindowSeconds)
	}

	return endpoint
}

func mapMediaPackageEndpointFromList(out types.OriginEndpoint) MediaPackageEndpoint {
	endpoint := MediaPackageEndpoint{
		ID:          utils.ToString(out.Id),
		ARN:         utils.ToString(out.Arn),
		ChannelID:   utils.ToString(out.ChannelId),
		Description: utils.ToString(out.Description),
		URL:         utils.ToString(out.Url),
		ManifestName: utils.ToString(
			out.ManifestName,
		),
	}

	if out.HlsPackage != nil {
		endpoint.SegmentDurationSecond = utils.ToInt32(out.HlsPackage.SegmentDurationSeconds)
		endpoint.PlaylistWindowSecond = utils.ToInt32(out.HlsPackage.PlaylistWindowSeconds)
	}

	return endpoint
}

package aws

import (
	"context"

	"ott8/internal/utils"

	"github.com/aws/aws-sdk-go-v2/service/medialive"
	"github.com/aws/aws-sdk-go-v2/service/medialive/types"
)

// MediaLiveStore is a thin AWS SDK wrapper for MediaLive inputs/channels and
// mapping SDK models into stable internal structs.

type MediaLiveCreateInputRequest struct {
	Name              string
	RoleARN           string
	InputType         string
	NetworkLocation   string
	MediaConnectFlows []string
}

type MediaLiveInput struct {
	ID                string   `json:"id,omitempty"`
	ARN               string   `json:"arn,omitempty"`
	Name              string   `json:"name,omitempty"`
	State             string   `json:"state,omitempty"`
	Type              string   `json:"type,omitempty"`
	AttachedChannels  []string `json:"attached_channels,omitempty"`
	MediaConnectFlows []string `json:"mediaconnect_flows,omitempty"`
}

type MediaLiveChannel struct {
	ID                        string   `json:"id,omitempty"`
	ARN                       string   `json:"arn,omitempty"`
	Name                      string   `json:"name,omitempty"`
	State                     string   `json:"state,omitempty"`
	ChannelClass              string   `json:"channel_class,omitempty"`
	PipelinesHealth           int32    `json:"pipelines_running_count,omitempty"`
	InputIDs                  []string `json:"input_ids,omitempty"`
	ActiveInputAttachmentName string   `json:"active_input_attachment_name,omitempty"`
}

type MediaLiveStore struct {
	client *medialive.Client
}

func NewMediaLiveStore(client *medialive.Client) *MediaLiveStore {
	return &MediaLiveStore{client: client}
}

func (s *MediaLiveStore) CreateInputFromMediaConnect(
	ctx context.Context,
	in MediaLiveCreateInputRequest,
) (MediaLiveInput, error) {
	flows := make([]types.MediaConnectFlowRequest, 0, len(in.MediaConnectFlows))
	for _, flowARN := range in.MediaConnectFlows {
		// mediaLive input accepts explicit MediaConnect flow ARN references.
		flows = append(flows, types.MediaConnectFlowRequest{
			FlowArn: utils.StringValue(flowARN),
		})
	}

	out, err := s.client.CreateInput(ctx, &medialive.CreateInputInput{
		Name:                 utils.StringValue(in.Name),
		RoleArn:              utils.OptionalString(in.RoleARN),
		Type:                 types.InputType(in.InputType),
		InputNetworkLocation: types.InputNetworkLocation(in.NetworkLocation),
		MediaConnectFlows:    flows,
	})
	if err != nil {
		return MediaLiveInput{}, err
	}

	return mapInput(out.Input), nil
}

func (s *MediaLiveStore) DescribeInput(
	ctx context.Context,
	inputID string,
) (MediaLiveInput, error) {
	out, err := s.client.DescribeInput(ctx, &medialive.DescribeInputInput{
		InputId: utils.StringValue(inputID),
	})
	if err != nil {
		return MediaLiveInput{}, err
	}

	return mapInputFromDescribe(out), nil
}

func (s *MediaLiveStore) ListInputs(ctx context.Context) ([]MediaLiveInput, error) {
	paginator := medialive.NewListInputsPaginator(s.client, &medialive.ListInputsInput{})
	inputs := make([]MediaLiveInput, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}

		for _, input := range page.Inputs {
			inputs = append(inputs, mapInput(&input))
		}
	}

	return inputs, nil
}

func (s *MediaLiveStore) DeleteInput(ctx context.Context, inputID string) error {
	_, err := s.client.DeleteInput(ctx, &medialive.DeleteInputInput{
		InputId: utils.StringValue(inputID),
	})
	return err
}

func (s *MediaLiveStore) CreateChannel(
	ctx context.Context,
	req medialive.CreateChannelInput,
) (MediaLiveChannel, error) {
	out, err := s.client.CreateChannel(ctx, &req)
	if err != nil {
		return MediaLiveChannel{}, err
	}

	return mapChannel(out.Channel), nil
}

func (s *MediaLiveStore) DescribeChannel(
	ctx context.Context,
	channelID string,
) (MediaLiveChannel, error) {
	out, err := s.client.DescribeChannel(ctx, &medialive.DescribeChannelInput{
		ChannelId: utils.StringValue(channelID),
	})
	if err != nil {
		return MediaLiveChannel{}, err
	}

	return mapChannelFromDescribe(out), nil
}

func (s *MediaLiveStore) ListChannels(ctx context.Context) ([]MediaLiveChannel, error) {
	paginator := medialive.NewListChannelsPaginator(s.client, &medialive.ListChannelsInput{})
	channels := make([]MediaLiveChannel, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}

		for _, ch := range page.Channels {
			channels = append(channels, mapChannelSummary(ch))
		}
	}

	return channels, nil
}

func (s *MediaLiveStore) StartChannel(ctx context.Context, channelID string) error {
	_, err := s.client.StartChannel(ctx, &medialive.StartChannelInput{
		ChannelId: utils.StringValue(channelID),
	})
	return err
}

func (s *MediaLiveStore) StopChannel(ctx context.Context, channelID string) error {
	_, err := s.client.StopChannel(ctx, &medialive.StopChannelInput{
		ChannelId: utils.StringValue(channelID),
	})
	return err
}

func (s *MediaLiveStore) DeleteChannel(ctx context.Context, channelID string) error {
	_, err := s.client.DeleteChannel(ctx, &medialive.DeleteChannelInput{
		ChannelId: utils.StringValue(channelID),
	})
	return err
}

func mapInput(input *types.Input) MediaLiveInput {
	if input == nil {
		return MediaLiveInput{}
	}

	out := MediaLiveInput{
		ID:               utils.ToString(input.Id),
		ARN:              utils.ToString(input.Arn),
		Name:             utils.ToString(input.Name),
		State:            string(input.State),
		Type:             string(input.Type),
		AttachedChannels: input.AttachedChannels,
	}

	out.MediaConnectFlows = mapMediaConnectFlows(input.MediaConnectFlows)
	return out
}

func mapInputFromDescribe(out *medialive.DescribeInputOutput) MediaLiveInput {
	if out == nil {
		return MediaLiveInput{}
	}

	result := MediaLiveInput{
		ID:               utils.ToString(out.Id),
		ARN:              utils.ToString(out.Arn),
		Name:             utils.ToString(out.Name),
		State:            string(out.State),
		Type:             string(out.Type),
		AttachedChannels: out.AttachedChannels,
	}

	result.MediaConnectFlows = mapMediaConnectFlows(out.MediaConnectFlows)
	return result
}

func mapMediaConnectFlows(flows []types.MediaConnectFlow) []string {
	out := make([]string, 0, len(flows))
	for _, f := range flows {
		if f.FlowArn == nil {
			continue
		}

		out = append(out, utils.ToString(f.FlowArn))
	}

	return out
}

func mapChannel(ch *types.Channel) MediaLiveChannel {
	if ch == nil {
		return MediaLiveChannel{}
	}

	return MediaLiveChannel{
		ID:              utils.ToString(ch.Id),
		ARN:             utils.ToString(ch.Arn),
		Name:            utils.ToString(ch.Name),
		State:           string(ch.State),
		ChannelClass:    string(ch.ChannelClass),
		PipelinesHealth: utils.ToInt32(ch.PipelinesRunningCount),
		InputIDs:        mapInputIDs(ch.InputAttachments),
	}
}

func mapChannelFromDescribe(out *medialive.DescribeChannelOutput) MediaLiveChannel {
	if out == nil {
		return MediaLiveChannel{}
	}

	channel := MediaLiveChannel{
		ID:              utils.ToString(out.Id),
		ARN:             utils.ToString(out.Arn),
		Name:            utils.ToString(out.Name),
		State:           string(out.State),
		ChannelClass:    string(out.ChannelClass),
		PipelinesHealth: utils.ToInt32(out.PipelinesRunningCount),
		InputIDs:        mapInputIDs(out.InputAttachments),
	}

	channel.ActiveInputAttachmentName = firstActiveInputAttachment(out.PipelineDetails)
	return channel
}

func mapInputIDs(attachments []types.InputAttachment) []string {
	out := make([]string, 0, len(attachments))
	for _, att := range attachments {
		if att.InputId == nil {
			continue
		}

		out = append(out, utils.ToString(att.InputId))
	}
	return out
}

func mapChannelSummary(ch types.ChannelSummary) MediaLiveChannel {
	return MediaLiveChannel{
		ID:              utils.ToString(ch.Id),
		ARN:             utils.ToString(ch.Arn),
		Name:            utils.ToString(ch.Name),
		State:           string(ch.State),
		ChannelClass:    string(ch.ChannelClass),
		PipelinesHealth: utils.ToInt32(ch.PipelinesRunningCount),
	}
}

func firstActiveInputAttachment(details []types.PipelineDetail) string {
	for _, detail := range details {
		active := utils.ToString(detail.ActiveInputAttachmentName)
		if active != "" {
			return active
		}
	}

	return ""
}

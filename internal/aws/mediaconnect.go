package aws

import (
	"context"
	"ott8/internal/utils"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/mediaconnect"
	"github.com/aws/aws-sdk-go-v2/service/mediaconnect/types"
)

// MediaConnectStore handles ingest flow CRUD and maps flow details needed to
// build OBS caller URLs and status output.
type MediaConnectCreateInput struct {
	Name              string
	AvailabilityZone  string
	SourceName        string
	SourceDescription string
	Protocol          string
	WhitelistCIDR     string
	StreamID          string
	ListenerPort      int32
	MinLatencyMS      int32
}

type MediaConnectFlow struct {
	ARN              string `json:"arn"`
	Name             string `json:"name"`
	AvailabilityZone string `json:"availability_zone,omitempty"`
	Status           string `json:"status,omitempty"`
	SourceName       string `json:"source_name,omitempty"`
	SourceProtocol   string `json:"source_protocol,omitempty"`
	IngestIP         string `json:"ingest_ip,omitempty"`
	IngestPort       int32  `json:"ingest_port,omitempty"`
}

type MediaConnectStore struct {
	client *mediaconnect.Client
}

func NewMediaConnectStore(client *mediaconnect.Client) *MediaConnectStore {
	return &MediaConnectStore{client: client}
}

func (s *MediaConnectStore) CreateFlow(
	ctx context.Context,
	in MediaConnectCreateInput,
) (MediaConnectFlow, error) {
	source := &types.SetSourceRequest{
		Name:          utils.StringValue(in.SourceName),
		Description:   utils.OptionalString(in.SourceDescription),
		Protocol:      types.Protocol(in.Protocol),
		WhitelistCidr: utils.StringValue(in.WhitelistCIDR),
		MinLatency:    utils.OptionalInt32(in.MinLatencyMS),
		StreamId:      utils.OptionalString(in.StreamID),
	}

	if strings.EqualFold(in.Protocol, "srt-listener") {
		// SRT listener uses IngestPort; other listener protocols use SourceListenerPort.
		source.IngestPort = utils.Int32Value(in.ListenerPort)
	} else {
		source.SourceListenerPort = utils.Int32Value(in.ListenerPort)
	}

	out, err := s.client.CreateFlow(ctx, &mediaconnect.CreateFlowInput{
		Name:             utils.StringValue(in.Name),
		AvailabilityZone: utils.StringValue(in.AvailabilityZone),
		Source:           source,
	})
	if err != nil {
		return MediaConnectFlow{}, err
	}

	return mapFlow(out.Flow), nil
}

func (s *MediaConnectStore) DescribeFlow(
	ctx context.Context,
	flowARN string,
) (MediaConnectFlow, error) {
	out, err := s.client.DescribeFlow(ctx, &mediaconnect.DescribeFlowInput{
		FlowArn: utils.StringValue(flowARN),
	})
	if err != nil {
		return MediaConnectFlow{}, err
	}

	return mapFlow(out.Flow), nil
}

func (s *MediaConnectStore) ListFlows(ctx context.Context) ([]MediaConnectFlow, error) {
	paginator := mediaconnect.NewListFlowsPaginator(s.client, &mediaconnect.ListFlowsInput{})
	flows := make([]MediaConnectFlow, 0)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}

		for _, flow := range page.Flows {
			flows = append(flows, mapListedFlow(flow))
		}
	}

	return flows, nil
}

func (s *MediaConnectStore) StartFlow(ctx context.Context, flowARN string) error {
	_, err := s.client.StartFlow(ctx, &mediaconnect.StartFlowInput{
		FlowArn: utils.StringValue(flowARN),
	})
	return err
}

func (s *MediaConnectStore) StopFlow(ctx context.Context, flowARN string) error {
	_, err := s.client.StopFlow(ctx, &mediaconnect.StopFlowInput{
		FlowArn: utils.StringValue(flowARN),
	})
	return err
}

func (s *MediaConnectStore) DeleteFlow(ctx context.Context, flowARN string) error {
	_, err := s.client.DeleteFlow(ctx, &mediaconnect.DeleteFlowInput{
		FlowArn: utils.StringValue(flowARN),
	})
	return err
}

func mapFlow(flow *types.Flow) MediaConnectFlow {
	if flow == nil {
		return MediaConnectFlow{}
	}

	result := MediaConnectFlow{
		ARN:              utils.ToString(flow.FlowArn),
		Name:             utils.ToString(flow.Name),
		AvailabilityZone: utils.ToString(flow.AvailabilityZone),
		Status:           string(flow.Status),
	}

	if flow.Source != nil {
		result.SourceName = utils.ToString(flow.Source.Name)
		result.IngestIP = utils.ToString(flow.Source.IngestIp)

		if flow.Source.IngestPort != nil {
			result.IngestPort = utils.ToInt32(flow.Source.IngestPort)
		}

		if flow.Source.Transport != nil {
			result.SourceProtocol = string(flow.Source.Transport.Protocol)
		}
	}

	return result
}

func mapListedFlow(flow types.ListedFlow) MediaConnectFlow {
	return MediaConnectFlow{
		ARN:              utils.ToString(flow.FlowArn),
		Name:             utils.ToString(flow.Name),
		AvailabilityZone: utils.ToString(flow.AvailabilityZone),
		Status:           string(flow.Status),
	}
}

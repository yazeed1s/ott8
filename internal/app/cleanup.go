package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ott8/internal/aws"
)

// Orphan cleanup discovers leftover resources by name prefix and deletes them in
// dependency-safe order with retries where AWS deletion is asynchronous.

const defaultOrphanPrefix = "ott8"

type OrphanCleanupInput struct {
	Prefix                  string
	DryRun                  bool
	WaitForCloudFrontDelete bool
	CloudFrontPollEvery     time.Duration
	CloudFrontWaitTimeout   time.Duration
	ChannelPollEvery        time.Duration
	ChannelWaitTimeout      time.Duration
}

type OrphanCleanupDiscovered struct {
	CloudFront          []aws.CloudFrontDistribution `json:"cloudfront,omitempty"`
	MediaLiveChannels   []aws.MediaLiveChannel       `json:"medialive_channels,omitempty"`
	MediaLiveInputs     []aws.MediaLiveInput         `json:"medialive_inputs,omitempty"`
	MediaPackageChannel []aws.MediaPackageChannel    `json:"mediapackage_channels,omitempty"`
	MediaPackageEPs     []aws.MediaPackageEndpoint   `json:"mediapackage_endpoints,omitempty"`
	MediaConnectFlows   []aws.MediaConnectFlow       `json:"mediaconnect_flows,omitempty"`
}

type OrphanCleanupDeleted struct {
	CloudFrontDistributionIDs []string `json:"cloudfront_distribution_ids,omitempty"`
	MediaLiveChannelIDs       []string `json:"medialive_channel_ids,omitempty"`
	MediaLiveInputIDs         []string `json:"medialive_input_ids,omitempty"`
	MediaPackageChannelIDs    []string `json:"mediapackage_channel_ids,omitempty"`
	MediaPackageEndpointIDs   []string `json:"mediapackage_endpoint_ids,omitempty"`
	MediaConnectFlowARNs      []string `json:"mediaconnect_flow_arns,omitempty"`
}

type OrphanCleanupOutput struct {
	Prefix     string                  `json:"prefix"`
	DryRun     bool                    `json:"dry_run"`
	Discovered OrphanCleanupDiscovered `json:"discovered"`
	Deleted    OrphanCleanupDeleted    `json:"deleted"`
	Errors     []string                `json:"errors,omitempty"`
}

func (s *PipelineService) CleanupOrphans(
	ctx context.Context,
	in OrphanCleanupInput,
) (OrphanCleanupOutput, error) {
	prefix := strings.TrimSpace(in.Prefix)
	if prefix == "" {
		prefix = defaultOrphanPrefix
	}

	out := OrphanCleanupOutput{
		Prefix: prefix,
		DryRun: in.DryRun,
	}

	pipelineLog("cleanup-orphans: discovering resources with prefix %q", prefix)
	discovered, err := s.discoverOrphans(ctx, prefix)
	if err != nil {
		return out, err
	}
	out.Discovered = discovered

	if in.DryRun {
		pipelineLog("cleanup-orphans: dry run complete")
		return out, nil
	}

	errs := make([]error, 0)

	for _, dist := range discovered.CloudFront {
		if strings.TrimSpace(dist.ID) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting CloudFront distribution %s", dist.ID)
		if err := s.cloudFront.Delete(ctx, dist.ID); err != nil {
			// first call may only disable; second call deletes after deploy completes.
			if in.WaitForCloudFrontDelete &&
				strings.Contains(err.Error(), "distribution disabled;") {
				if _, waitErr := s.waitForCloudFrontDisabledAndDeployed(
					ctx,
					dist.ID,
					defaultDuration(in.CloudFrontPollEvery, defaultCloudFrontPollEvery),
					defaultDuration(in.CloudFrontWaitTimeout, defaultCloudFrontTimeout),
				); waitErr != nil {
					errs = append(
						errs,
						fmt.Errorf("wait for CloudFront disable/deploy %s: %w", dist.ID, waitErr),
					)
					continue
				}

				if retryErr := s.cloudFront.Delete(ctx, dist.ID); retryErr != nil {
					if !isNotFoundError(retryErr) {
						errs = append(
							errs,
							fmt.Errorf("delete CloudFront distribution %s: %w", dist.ID, retryErr),
						)
						continue
					}
				}
			} else if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete CloudFront distribution %s: %w", dist.ID, err))
				continue
			}
		}

		out.Deleted.CloudFrontDistributionIDs = append(
			out.Deleted.CloudFrontDistributionIDs,
			dist.ID,
		)
	}

	for _, channel := range discovered.MediaLiveChannels {
		if strings.TrimSpace(channel.ID) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting MediaLive channel %s", channel.ID)

		status, err := s.mediaLive.ChannelStatus(ctx, channel.ID)
		if err == nil {
			state := strings.ToUpper(strings.TrimSpace(status.State))
			// channel must be idle before delete; running channels reject delete.
			// stopping or recovering channels may still reject delete, so stop if not already stopping.
			if state == "RUNNING" || state == "STARTING" || state == "RECOVERING" ||
				state == "STOPPING" {
				if stopErr := s.mediaLive.StopChannel(ctx, channel.ID); stopErr != nil &&
					!isNotFoundError(stopErr) {
					errs = append(
						errs,
						fmt.Errorf("stop MediaLive channel %s: %w", channel.ID, stopErr),
					)
				} else if _, waitErr := s.waitForChannelState(
					ctx,
					channel.ID,
					"IDLE",
					defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
					defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
				); waitErr != nil {
					errs = append(errs, fmt.Errorf("wait for MediaLive channel idle %s: %w", channel.ID, waitErr))
				}
			}
		} else if !isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("describe MediaLive channel %s: %w", channel.ID, err))
		}

		if err := s.mediaLive.DeleteChannel(ctx, channel.ID); err != nil && !isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("delete MediaLive channel %s: %w", channel.ID, err))
			continue
		}

		out.Deleted.MediaLiveChannelIDs = append(out.Deleted.MediaLiveChannelIDs, channel.ID)
		if err := s.waitForChannelDeleted(
			ctx,
			channel.ID,
			defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
			defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
		); err != nil {
			errs = append(
				errs,
				fmt.Errorf("wait for MediaLive channel deletion %s: %w", channel.ID, err),
			)
		}
	}

	for _, input := range discovered.MediaLiveInputs {
		if strings.TrimSpace(input.ID) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting MediaLive input %s", input.ID)
		if err := s.deleteMediaLiveInputWithRetry(
			ctx,
			input.ID,
			defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
			defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
		); err != nil && !isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("delete MediaLive input %s: %w", input.ID, err))
			continue
		}

		out.Deleted.MediaLiveInputIDs = append(out.Deleted.MediaLiveInputIDs, input.ID)
	}

	for _, endpoint := range discovered.MediaPackageEPs {
		if strings.TrimSpace(endpoint.ID) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting MediaPackage endpoint %s", endpoint.ID)
		// endpoint must be removed before channel deletion.
		if err := s.mediaPackage.DeleteEndpoint(ctx, endpoint.ID); err != nil &&
			!isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("delete MediaPackage endpoint %s: %w", endpoint.ID, err))
			continue
		}

		out.Deleted.MediaPackageEndpointIDs = append(
			out.Deleted.MediaPackageEndpointIDs,
			endpoint.ID,
		)
	}

	for _, channel := range discovered.MediaPackageChannel {
		if strings.TrimSpace(channel.ID) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting MediaPackage channel %s", channel.ID)
		if err := s.mediaPackage.DeleteChannel(ctx, channel.ID); err != nil &&
			!isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("delete MediaPackage channel %s: %w", channel.ID, err))
			continue
		}

		out.Deleted.MediaPackageChannelIDs = append(out.Deleted.MediaPackageChannelIDs, channel.ID)
	}

	for _, flow := range discovered.MediaConnectFlows {
		if strings.TrimSpace(flow.ARN) == "" {
			continue
		}

		pipelineLog("cleanup-orphans: deleting MediaConnect flow %s", flow.ARN)
		_, err := s.deleteMediaConnectFlowWithRetry(
			ctx,
			flow.ARN,
			defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
			defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
		)
		if err != nil && !isNotFoundError(err) {
			errs = append(errs, fmt.Errorf("delete MediaConnect flow %s: %w", flow.ARN, err))
			continue
		}

		out.Deleted.MediaConnectFlowARNs = append(out.Deleted.MediaConnectFlowARNs, flow.ARN)
	}

	if len(errs) > 0 {
		out.Errors = errorStrings(errs)
		return out, errors.Join(errs...)
	}

	pipelineLog("cleanup-orphans: done")
	return out, nil
}

func (s *PipelineService) discoverOrphans(
	ctx context.Context,
	prefix string,
) (OrphanCleanupDiscovered, error) {
	out := OrphanCleanupDiscovered{}

	flows, err := s.mediaConnect.ListFlows(ctx)
	if err != nil {
		return out, fmt.Errorf("list MediaConnect flows: %w", err)
	}
	for _, flow := range flows {
		if hasPrefixCI(flow.Name, prefix) {
			out.MediaConnectFlows = append(out.MediaConnectFlows, flow)
		}
	}
	sort.Slice(out.MediaConnectFlows, func(i, j int) bool {
		return out.MediaConnectFlows[i].ARN < out.MediaConnectFlows[j].ARN
	})

	inputs, err := s.mediaLive.ListInputs(ctx)
	if err != nil {
		return out, fmt.Errorf("list MediaLive inputs: %w", err)
	}
	for _, input := range inputs {
		if hasPrefixCI(input.Name, prefix) {
			out.MediaLiveInputs = append(out.MediaLiveInputs, input)
		}
	}
	sort.Slice(out.MediaLiveInputs, func(i, j int) bool {
		return out.MediaLiveInputs[i].ID < out.MediaLiveInputs[j].ID
	})

	channels, err := s.mediaLive.ListChannels(ctx)
	if err != nil {
		return out, fmt.Errorf("list MediaLive channels: %w", err)
	}
	for _, channel := range channels {
		if hasPrefixCI(channel.Name, prefix) {
			out.MediaLiveChannels = append(out.MediaLiveChannels, channel)
		}
	}
	sort.Slice(out.MediaLiveChannels, func(i, j int) bool {
		return out.MediaLiveChannels[i].ID < out.MediaLiveChannels[j].ID
	})

	mpChannels, err := s.mediaPackage.ListChannels(ctx)
	if err != nil {
		return out, fmt.Errorf("list MediaPackage channels: %w", err)
	}
	for _, channel := range mpChannels {
		if hasPrefixCI(channel.ID, prefix) {
			out.MediaPackageChannel = append(out.MediaPackageChannel, channel)
		}
	}
	sort.Slice(out.MediaPackageChannel, func(i, j int) bool {
		return out.MediaPackageChannel[i].ID < out.MediaPackageChannel[j].ID
	})

	mpEndpoints, err := s.mediaPackage.ListEndpoints(ctx)
	if err != nil {
		return out, fmt.Errorf("list MediaPackage endpoints: %w", err)
	}
	for _, endpoint := range mpEndpoints {
		if hasPrefixCI(endpoint.ID, prefix) || hasPrefixCI(endpoint.ChannelID, prefix) {
			out.MediaPackageEPs = append(out.MediaPackageEPs, endpoint)
		}
	}
	sort.Slice(out.MediaPackageEPs, func(i, j int) bool {
		return out.MediaPackageEPs[i].ID < out.MediaPackageEPs[j].ID
	})

	distributions, err := s.cloudFront.ListDistributions(ctx)
	if err != nil {
		return out, fmt.Errorf("list CloudFront distributions: %w", err)
	}
	for _, distribution := range distributions {
		if hasPrefixCI(distribution.Comment, prefix) {
			out.CloudFront = append(out.CloudFront, distribution)
		}
	}
	sort.Slice(out.CloudFront, func(i, j int) bool {
		return out.CloudFront[i].ID < out.CloudFront[j].ID
	})

	return out, nil
}

func hasPrefixCI(value, prefix string) bool {
	return strings.HasPrefix(
		strings.ToLower(strings.TrimSpace(value)),
		strings.ToLower(strings.TrimSpace(prefix)),
	)
}

func errorStrings(errs []error) []string {
	out := make([]string, 0, len(errs))
	for _, err := range errs {
		if err == nil {
			continue
		}

		out = append(out, err.Error())
	}

	return out
}

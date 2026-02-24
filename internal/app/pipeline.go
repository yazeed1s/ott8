package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"ott8/internal/aws"

	"github.com/aws/aws-sdk-go-v2/service/medialive"
)

// PipelineService orchestrates end-to-end resource creation, readiness checks,
// and teardown across MediaConnect, MediaLive, MediaPackage, and CloudFront.

const (
	defaultChannelPollEvery    = 10 * time.Second
	defaultChannelWaitTimeout  = 20 * time.Minute
	defaultCloudFrontPollEvery = 15 * time.Second
	defaultCloudFrontTimeout   = 45 * time.Minute
	defaultInputPollEvery      = 5 * time.Second
	defaultInputWaitTimeout    = 20 * time.Minute
	defaultPlaybackPollEvery   = 5 * time.Second
	defaultPlaybackTimeout     = 20 * time.Minute
	defaultCleanupPollEvery    = 5 * time.Second
	defaultCleanupWaitTimeout  = 20 * time.Minute
)

type PipelineRunInput struct {
	MediaConnect            aws.MediaConnectCreateInput
	MediaLiveInput          aws.MediaLiveCreateInputRequest
	MediaPackageChannel     aws.MediaPackageCreateChannelInput
	MediaPackageEndpoint    aws.MediaPackageCreateEndpointInput
	MediaLiveChannelRequest string
	MediaLiveChannelName    string
	MediaLiveChannelRoleARN string
	CloudFrontComment       string
	CloudFrontManifestPath  string
	CloudFrontManifestTTL   int64
	CloudFrontSegmentTTL    int64
	WaitForChannelRunning   bool
	ChannelPollEvery        time.Duration
	ChannelWaitTimeout      time.Duration
	WaitForInputActive      bool
	InputPollEvery          time.Duration
	InputWaitTimeout        time.Duration
	WaitForCloudFront       bool
	CloudFrontPollEvery     time.Duration
	CloudFrontWaitTimeout   time.Duration
	WaitForPlaybackReady    bool
	PlaybackPollEvery       time.Duration
	PlaybackWaitTimeout     time.Duration
}

type PipelineRunOutput struct {
	MediaConnect      aws.MediaConnectFlow       `json:"mediaconnect"`
	MediaLiveInput    aws.MediaLiveInput         `json:"medialive_input"`
	MediaPackage      aws.MediaPackageResource   `json:"mediapackage"`
	MediaLiveChannel  aws.MediaLiveChannel       `json:"medialive_channel"`
	CloudFront        aws.CloudFrontDistribution `json:"cloudfront"`
	OBSURL            string                     `json:"obs_url,omitempty"`
	OriginPlaybackURL string                     `json:"origin_playback_url,omitempty"`
	CDNPlaybackURL    string                     `json:"cdn_playback_url,omitempty"`
	PlayerURL         string                     `json:"player_url,omitempty"`
}

type PipelineCleanupInput struct {
	CloudFrontDistributionID string
	MediaLiveChannelID       string
	MediaLiveInputID         string
	MediaPackageChannelID    string
	MediaPackageEndpointID   string
	MediaConnectFlowARN      string
	WaitForCloudFrontDelete  bool
	CloudFrontPollEvery      time.Duration
	CloudFrontWaitTimeout    time.Duration
}

type PipelineCleanupOutput struct {
	CloudFrontDeleted       bool `json:"cloudfront_deleted"`
	MediaLiveChannelStopped bool `json:"medialive_channel_stopped"`
	MediaLiveChannelDeleted bool `json:"medialive_channel_deleted"`
	MediaLiveInputDeleted   bool `json:"medialive_input_deleted"`
	MediaPackageDeleted     bool `json:"mediapackage_deleted"`
	MediaConnectStopped     bool `json:"mediaconnect_stopped"`
	MediaConnectDeleted     bool `json:"mediaconnect_deleted"`
}

type PipelineService struct {
	mediaConnect *MediaConnectService
	mediaLive    *MediaLiveService
	mediaPackage *MediaPackageService
	cloudFront   *CloudFrontService
}

func NewPipelineService(
	mediaConnect *MediaConnectService,
	mediaLive *MediaLiveService,
	mediaPackage *MediaPackageService,
	cloudFront *CloudFrontService,
) *PipelineService {
	return &PipelineService{
		mediaConnect: mediaConnect,
		mediaLive:    mediaLive,
		mediaPackage: mediaPackage,
		cloudFront:   cloudFront,
	}
}

func (s *PipelineService) Run(ctx context.Context, in PipelineRunInput) (PipelineRunOutput, error) {
	if strings.TrimSpace(in.MediaLiveChannelRequest) == "" {
		return PipelineRunOutput{}, errors.New("MediaLive channel request file is required")
	}

	pipelineLog("creating MediaConnect flow: %s", in.MediaConnect.Name)
	flow, err := s.mediaConnect.Apply(ctx, in.MediaConnect)
	if err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog(
		"MediaConnect flow ready: arn=%s ingest=%s:%d",
		flow.ARN,
		flow.IngestIP,
		flow.IngestPort,
	)
	obsURL := buildOBSSRTURL(flow, in.MediaConnect.MinLatencyMS, in.MediaConnect.StreamID)
	if strings.TrimSpace(obsURL) != "" {
		pipelineLog("OBS ingest URL: %s", obsURL)
	}

	pipelineLog("starting MediaConnect flow")
	if err := s.mediaConnect.Start(ctx, flow.ARN); err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog("MediaConnect flow start requested")

	mlInputReq := in.MediaLiveInput
	if len(mlInputReq.MediaConnectFlows) == 0 {
		// auto-wire the newly created flow unless caller provided overrides.
		mlInputReq.MediaConnectFlows = []string{flow.ARN}
	}

	pipelineLog("creating MediaLive input: %s", mlInputReq.Name)
	mlInput, err := s.mediaLive.ApplyInput(ctx, mlInputReq)
	if err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog("MediaLive input ready: id=%s", mlInput.ID)

	mpChannel := in.MediaPackageChannel
	if strings.TrimSpace(mpChannel.ChannelID) == "" {
		return PipelineRunOutput{}, errors.New("MediaPackage channel ID is required")
	}

	mpEndpoint := in.MediaPackageEndpoint
	if strings.TrimSpace(mpEndpoint.ChannelID) == "" {
		mpEndpoint.ChannelID = mpChannel.ChannelID
	}

	pipelineLog(
		"ensuring MediaPackage resources: channel=%s endpoint=%s",
		mpChannel.ChannelID,
		mpEndpoint.EndpointID,
	)
	mpResource, err := s.mediaPackage.Apply(ctx, mpChannel, mpEndpoint)
	if err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog("MediaPackage endpoint ready: %s", mpResource.Endpoint.URL)

	pipelineLog("loading channel request template: %s", in.MediaLiveChannelRequest)
	channelReq, err := loadChannelRequestWithReplacements(
		in.MediaLiveChannelRequest,
		map[string]string{
			"<ML_INPUT_ID>":             mlInput.ID,
			"<MEDIAPACKAGE_CHANNEL_ID>": mpResource.Channel.ID,
			"<MEDIA_LIVE_ROLE_ARN>":     in.MediaLiveChannelRoleARN,
		},
	)
	if err != nil {
		return PipelineRunOutput{}, err
	}

	if strings.TrimSpace(in.MediaLiveChannelName) != "" {
		channelReq.Name = &in.MediaLiveChannelName
	}

	if strings.TrimSpace(in.MediaLiveChannelRoleARN) != "" {
		channelReq.RoleArn = &in.MediaLiveChannelRoleARN
	}

	pipelineLog("creating MediaLive channel")
	mlChannel, err := s.mediaLive.ApplyChannel(ctx, channelReq)
	if err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog("MediaLive channel created: id=%s state=%s", mlChannel.ID, mlChannel.State)

	pipelineLog("waiting for MediaLive channel to be IDLE before start")
	// mediaLive channels must finish creation and settle to IDLE before start.
	readyChannel, err := s.waitForChannelState(
		ctx,
		mlChannel.ID,
		"IDLE",
		defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
		defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
	)
	if err != nil {
		return PipelineRunOutput{}, err
	}

	mlChannel = readyChannel

	pipelineLog("starting MediaLive channel: id=%s", mlChannel.ID)
	if err := s.mediaLive.StartChannel(ctx, mlChannel.ID); err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog("MediaLive start requested")

	if in.WaitForChannelRunning {
		pipelineLog("waiting for MediaLive channel to reach RUNNING")
		runningChannel, err := s.waitForChannelState(
			ctx,
			mlChannel.ID,
			"RUNNING",
			defaultDuration(in.ChannelPollEvery, defaultChannelPollEvery),
			defaultDuration(in.ChannelWaitTimeout, defaultChannelWaitTimeout),
		)
		if err != nil {
			return PipelineRunOutput{}, err
		}

		mlChannel = runningChannel
		pipelineLog("MediaLive channel RUNNING")
	}

	if in.WaitForInputActive {
		pipelineLog("waiting for MediaLive active input signal")
		activeInputChannel, err := s.waitForChannelActiveInput(
			ctx,
			mlChannel.ID,
			defaultDuration(in.InputPollEvery, defaultInputPollEvery),
			defaultDuration(in.InputWaitTimeout, defaultInputWaitTimeout),
		)
		if err != nil {
			return PipelineRunOutput{}, err
		}

		mlChannel = activeInputChannel
		pipelineLog("MediaLive active input detected: %s", mlChannel.ActiveInputAttachmentName)
	}

	originPlaybackURL := strings.TrimSpace(mpResource.Endpoint.URL)
	if originPlaybackURL == "" {
		return PipelineRunOutput{}, errors.New("MediaPackage endpoint URL was empty")
	}

	pipelineLog("creating CloudFront distribution from origin URL")
	cfDistribution, err := s.cloudFront.Apply(
		ctx,
		originPlaybackURL,
		in.CloudFrontComment,
		in.CloudFrontManifestPath,
		in.CloudFrontManifestTTL,
		in.CloudFrontSegmentTTL,
	)
	if err != nil {
		return PipelineRunOutput{}, err
	}
	pipelineLog(
		"CloudFront distribution created: id=%s status=%s",
		cfDistribution.ID,
		cfDistribution.Status,
	)

	if in.WaitForCloudFront {
		pipelineLog("waiting for CloudFront to reach Deployed")
		deployedDist, err := s.waitForCloudFrontState(
			ctx,
			cfDistribution.ID,
			cfDistribution.PlaybackPath,
			"Deployed",
			defaultDuration(in.CloudFrontPollEvery, defaultCloudFrontPollEvery),
			defaultDuration(in.CloudFrontWaitTimeout, defaultCloudFrontTimeout),
		)
		if err != nil {
			return PipelineRunOutput{}, err
		}

		cfDistribution = deployedDist
		pipelineLog("CloudFront deployed: domain=%s", cfDistribution.DomainName)
	}

	cdnPlaybackURL := strings.TrimSpace(cfDistribution.PlaybackURL)

	if in.WaitForPlaybackReady {
		// strict mode verifies playable manifests
		pipelineLog("waiting for origin manifest to be playable")
		if err := waitForManifestReady(
			ctx,
			originPlaybackURL,
			"origin",
			false,
			defaultDuration(in.PlaybackPollEvery, defaultPlaybackPollEvery),
			defaultDuration(in.PlaybackWaitTimeout, defaultPlaybackTimeout),
		); err != nil {
			return PipelineRunOutput{}, err
		}

		if strings.TrimSpace(cdnPlaybackURL) != "" {
			pipelineLog("waiting for CDN manifest to be playable")
			if err := waitForManifestReady(
				ctx,
				cdnPlaybackURL,
				"cdn",
				true,
				defaultDuration(in.PlaybackPollEvery, defaultPlaybackPollEvery),
				defaultDuration(in.PlaybackWaitTimeout, defaultPlaybackTimeout),
			); err != nil {
				return PipelineRunOutput{}, err
			}
		}
	}

	pipelineLog("pipeline completed")

	return PipelineRunOutput{
		MediaConnect:      flow,
		MediaLiveInput:    mlInput,
		MediaPackage:      mpResource,
		MediaLiveChannel:  mlChannel,
		CloudFront:        cfDistribution,
		OBSURL:            obsURL,
		OriginPlaybackURL: originPlaybackURL,
		CDNPlaybackURL:    cdnPlaybackURL,
		PlayerURL:         buildPlayerURL(originPlaybackURL, cdnPlaybackURL),
	}, nil
}

func (s *PipelineService) waitForChannelActiveInput(
	ctx context.Context,
	channelID string,
	pollEvery time.Duration,
	timeout time.Duration,
) (aws.MediaLiveChannel, error) {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastActive := ""

	for {
		status, err := s.mediaLive.ChannelStatus(ctx, channelID)
		if err != nil {
			return aws.MediaLiveChannel{}, err
		}

		active := strings.TrimSpace(status.ActiveInputAttachmentName)
		if active != lastActive {
			if active == "" {
				pipelineLog(
					"MediaLive channel %s active_input=<none> (waiting for signal)",
					channelID,
				)
			} else {
				pipelineLog("MediaLive channel %s active_input=%s", channelID, active)
			}
			lastActive = active
		}

		if active != "" {
			return status, nil
		}

		if time.Since(start) > timeout {
			return aws.MediaLiveChannel{}, fmt.Errorf(
				"timeout waiting for MediaLive channel %s to detect active input",
				channelID,
			)
		}

		select {
		case <-ctx.Done():
			return aws.MediaLiveChannel{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) Cleanup(
	ctx context.Context,
	in PipelineCleanupInput,
) (PipelineCleanupOutput, error) {
	out := PipelineCleanupOutput{}
	errs := make([]error, 0)

	if strings.TrimSpace(in.CloudFrontDistributionID) != "" {
		pipelineLog("cleanup: deleting CloudFront distribution %s", in.CloudFrontDistributionID)
		if err := s.cloudFront.Delete(ctx, in.CloudFrontDistributionID); err != nil {
			if in.WaitForCloudFrontDelete &&
				strings.Contains(err.Error(), "distribution disabled;") {
				pipelineLog("cleanup: CloudFront disabled, waiting before final delete")
				if _, waitErr := s.waitForCloudFrontDisabledAndDeployed(
					ctx,
					in.CloudFrontDistributionID,
					defaultDuration(in.CloudFrontPollEvery, defaultCloudFrontPollEvery),
					defaultDuration(in.CloudFrontWaitTimeout, defaultCloudFrontTimeout),
				); waitErr != nil {
					errs = append(
						errs,
						fmt.Errorf("wait for CloudFront disable/deploy: %w", waitErr),
					)
				} else if retryErr := s.cloudFront.Delete(ctx, in.CloudFrontDistributionID); retryErr != nil && !isNotFoundError(retryErr) {
					errs = append(errs, fmt.Errorf("delete CloudFront distribution: %w", retryErr))
				} else {
					out.CloudFrontDeleted = true
				}
			} else if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete CloudFront distribution: %w", err))
			} else {
				out.CloudFrontDeleted = true
			}
		} else {
			out.CloudFrontDeleted = true
		}
	}

	if strings.TrimSpace(in.MediaLiveChannelID) != "" {
		pipelineLog("cleanup: stopping/deleting MediaLive channel %s", in.MediaLiveChannelID)
		channelStatus, err := s.mediaLive.ChannelStatus(ctx, in.MediaLiveChannelID)
		if err != nil {
			if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("read MediaLive channel status: %w", err))
			}
		} else {
			state := strings.ToUpper(strings.TrimSpace(channelStatus.State))
			if state == "RUNNING" || state == "STARTING" || state == "RECOVERING" || state == "STOPPING" {
				if err := s.mediaLive.StopChannel(ctx, in.MediaLiveChannelID); err != nil {
					if !isNotFoundError(err) {
						errs = append(errs, fmt.Errorf("stop MediaLive channel: %w", err))
					}
				} else {
					out.MediaLiveChannelStopped = true
					if _, err := s.waitForChannelState(
						ctx,
						in.MediaLiveChannelID,
						"IDLE",
						defaultChannelPollEvery,
						defaultChannelWaitTimeout,
					); err != nil {
						errs = append(errs, fmt.Errorf("wait for MediaLive channel idle: %w", err))
					}
				}
			}
		}

		if err := s.mediaLive.DeleteChannel(ctx, in.MediaLiveChannelID); err != nil {
			if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete MediaLive channel: %w", err))
			} else {
				out.MediaLiveChannelDeleted = true
			}
		} else {
			out.MediaLiveChannelDeleted = true
		}

		if out.MediaLiveChannelDeleted {
			if err := s.waitForChannelDeleted(
				ctx,
				in.MediaLiveChannelID,
				defaultCleanupPollEvery,
				defaultCleanupWaitTimeout,
			); err != nil {
				errs = append(errs, fmt.Errorf("wait for MediaLive channel deletion: %w", err))
			}
		}
	}

	if strings.TrimSpace(in.MediaLiveInputID) != "" {
		pipelineLog("cleanup: deleting MediaLive input %s", in.MediaLiveInputID)
		if err := s.deleteMediaLiveInputWithRetry(
			ctx,
			in.MediaLiveInputID,
			defaultCleanupPollEvery,
			defaultCleanupWaitTimeout,
		); err != nil {
			if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete MediaLive input: %w", err))
			} else {
				out.MediaLiveInputDeleted = true
			}
		} else {
			out.MediaLiveInputDeleted = true
		}
	}

	if strings.TrimSpace(in.MediaPackageChannelID) != "" &&
		strings.TrimSpace(in.MediaPackageEndpointID) != "" {
		pipelineLog(
			"cleanup: deleting MediaPackage endpoint/channel %s/%s",
			in.MediaPackageEndpointID,
			in.MediaPackageChannelID,
		)
		if err := s.mediaPackage.Delete(ctx, in.MediaPackageChannelID, in.MediaPackageEndpointID); err != nil {
			if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete MediaPackage resources: %w", err))
			} else {
				out.MediaPackageDeleted = true
			}
		} else {
			out.MediaPackageDeleted = true
		}
	}

	if strings.TrimSpace(in.MediaConnectFlowARN) != "" {
		pipelineLog("cleanup: stopping/deleting MediaConnect flow %s", in.MediaConnectFlowARN)
		stopped, err := s.deleteMediaConnectFlowWithRetry(
			ctx,
			in.MediaConnectFlowARN,
			defaultCleanupPollEvery,
			defaultCleanupWaitTimeout,
		)
		if stopped {
			out.MediaConnectStopped = true
		}
		if err != nil {
			if !isNotFoundError(err) {
				errs = append(errs, fmt.Errorf("delete MediaConnect flow: %w", err))
			} else {
				out.MediaConnectDeleted = true
			}
		} else {
			out.MediaConnectDeleted = true
		}
	}

	if len(errs) > 0 {
		return out, errors.Join(errs...)
	}

	return out, nil
}

func (s *PipelineService) waitForChannelState(
	ctx context.Context,
	channelID string,
	targetState string,
	pollEvery time.Duration,
	timeout time.Duration,
) (aws.MediaLiveChannel, error) {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastState := ""

	for {
		status, err := s.mediaLive.ChannelStatus(ctx, channelID)
		if err != nil {
			return aws.MediaLiveChannel{}, err
		}

		if !strings.EqualFold(lastState, status.State) {
			pipelineLog(
				"MediaLive channel %s state=%s (waiting for %s)",
				channelID,
				status.State,
				targetState,
			)
			lastState = status.State
		}

		if strings.EqualFold(status.State, targetState) {
			return status, nil
		}

		if time.Since(start) > timeout {
			return aws.MediaLiveChannel{}, fmt.Errorf(
				"timeout waiting for MediaLive channel %s to become %s (last state: %s)",
				channelID,
				targetState,
				status.State,
			)
		}

		select {
		case <-ctx.Done():
			return aws.MediaLiveChannel{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) waitForChannelDeleted(
	ctx context.Context,
	channelID string,
	pollEvery time.Duration,
	timeout time.Duration,
) error {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastState := ""

	for {
		status, err := s.mediaLive.ChannelStatus(ctx, channelID)
		if err != nil {
			if isNotFoundError(err) {
				return nil
			}
			return err
		}

		// MediaLive may keep a DELETED tombstone state briefly before 404.
		if strings.EqualFold(strings.TrimSpace(status.State), "DELETED") {
			return nil
		}

		if !strings.EqualFold(lastState, status.State) {
			pipelineLog(
				"MediaLive channel %s state=%s (waiting for DELETED/not found)",
				channelID,
				status.State,
			)
			lastState = status.State
		}

		if time.Since(start) > timeout {
			return fmt.Errorf("timeout waiting for MediaLive channel %s deletion", channelID)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) deleteMediaLiveInputWithRetry(
	ctx context.Context,
	inputID string,
	pollEvery time.Duration,
	timeout time.Duration,
) error {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastDetail := ""

	for {
		err := s.mediaLive.DeleteInput(ctx, inputID)
		if err == nil || isNotFoundError(err) {
			return nil
		}

		if !isMediaLiveInputBusyError(err) {
			return err
		}

		status, statusErr := s.mediaLive.InputStatus(ctx, inputID)
		detail := "unknown"
		if statusErr == nil {
			detail = fmt.Sprintf(
				"state=%s attached_channels=%v",
				status.State,
				status.AttachedChannels,
			)
		}
		if detail != lastDetail {
			pipelineLog("MediaLive input %s still busy (%s), retrying delete", inputID, detail)
			lastDetail = detail
		}

		if time.Since(start) > timeout {
			return fmt.Errorf("timeout waiting to delete MediaLive input %s: %w", inputID, err)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) waitForMediaConnectState(
	ctx context.Context,
	flowARN string,
	targetState string,
	pollEvery time.Duration,
	timeout time.Duration,
) (aws.MediaConnectFlow, error) {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastState := ""

	for {
		status, err := s.mediaConnect.Status(ctx, flowARN)
		if err != nil {
			return aws.MediaConnectFlow{}, err
		}

		if !strings.EqualFold(lastState, status.Status) {
			pipelineLog(
				"MediaConnect flow %s state=%s (waiting for %s)",
				flowARN,
				status.Status,
				targetState,
			)
			lastState = status.Status
		}

		if strings.EqualFold(status.Status, targetState) {
			return status, nil
		}

		if time.Since(start) > timeout {
			return aws.MediaConnectFlow{}, fmt.Errorf(
				"timeout waiting for MediaConnect flow %s to become %s (last state: %s)",
				flowARN,
				targetState,
				status.Status,
			)
		}

		select {
		case <-ctx.Done():
			return aws.MediaConnectFlow{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) deleteMediaConnectFlowWithRetry(
	ctx context.Context,
	flowARN string,
	pollEvery time.Duration,
	timeout time.Duration,
) (bool, error) {
	stopped := false

	status, err := s.mediaConnect.Status(ctx, flowARN)
	if err != nil {
		if isNotFoundError(err) {
			return stopped, nil
		}
		return stopped, err
	}

	if !strings.EqualFold(strings.TrimSpace(status.Status), "STANDBY") {
		if stopErr := s.mediaConnect.Stop(ctx, flowARN); stopErr != nil &&
			!isNotFoundError(stopErr) &&
			!isMediaConnectStopNotNeededError(stopErr) {
			return stopped, stopErr
		}
		stopped = true

		if _, waitErr := s.waitForMediaConnectState(ctx, flowARN, "STANDBY", pollEvery, timeout); waitErr != nil {
			return stopped, waitErr
		}
	}

	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	for {
		deleteErr := s.mediaConnect.Delete(ctx, flowARN)
		if deleteErr == nil || isNotFoundError(deleteErr) {
			return stopped, nil
		}

		if !isMediaConnectNotStandbyError(deleteErr) {
			return stopped, deleteErr
		}

		if _, waitErr := s.waitForMediaConnectState(ctx, flowARN, "STANDBY", pollEvery, timeout); waitErr != nil {
			return stopped, waitErr
		}

		if time.Since(start) > timeout {
			return stopped, fmt.Errorf(
				"timeout waiting to delete MediaConnect flow %s: %w",
				flowARN,
				deleteErr,
			)
		}

		select {
		case <-ctx.Done():
			return stopped, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) waitForCloudFrontState(
	ctx context.Context,
	distributionID string,
	playbackPath string,
	targetState string,
	pollEvery time.Duration,
	timeout time.Duration,
) (aws.CloudFrontDistribution, error) {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastStatus := ""

	for {
		status, err := s.cloudFront.Status(ctx, distributionID, playbackPath)
		if err != nil {
			return aws.CloudFrontDistribution{}, err
		}

		if !strings.EqualFold(lastStatus, status.Status) {
			pipelineLog(
				"CloudFront distribution %s status=%s enabled=%t (waiting for %s)",
				distributionID,
				status.Status,
				status.Enabled,
				targetState,
			)
			lastStatus = status.Status
		}

		if strings.EqualFold(status.Status, targetState) {
			return status, nil
		}

		if time.Since(start) > timeout {
			return aws.CloudFrontDistribution{}, fmt.Errorf(
				"timeout waiting for CloudFront distribution %s to become %s (last status: %s)",
				distributionID,
				targetState,
				status.Status,
			)
		}

		select {
		case <-ctx.Done():
			return aws.CloudFrontDistribution{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *PipelineService) waitForCloudFrontDisabledAndDeployed(
	ctx context.Context,
	distributionID string,
	pollEvery time.Duration,
	timeout time.Duration,
) (aws.CloudFrontDistribution, error) {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastSignature := ""

	for {
		status, err := s.cloudFront.Status(ctx, distributionID, "")
		if err != nil {
			return aws.CloudFrontDistribution{}, err
		}

		signature := fmt.Sprintf("%s/%t", status.Status, status.Enabled)
		if signature != lastSignature {
			pipelineLog(
				"CloudFront distribution %s status=%s enabled=%t (waiting for disabled+Deployed)",
				distributionID,
				status.Status,
				status.Enabled,
			)
			lastSignature = signature
		}

		if strings.EqualFold(status.Status, "Deployed") && !status.Enabled {
			return status, nil
		}

		if time.Since(start) > timeout {
			return aws.CloudFrontDistribution{}, fmt.Errorf(
				"timeout waiting for CloudFront distribution %s to be disabled and deployed (last status: %s, enabled: %t)",
				distributionID,
				status.Status,
				status.Enabled,
			)
		}

		select {
		case <-ctx.Done():
			return aws.CloudFrontDistribution{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func waitForManifestReady(
	ctx context.Context,
	manifestURL string,
	label string,
	requireCORS bool,
	pollEvery time.Duration,
	timeout time.Duration,
) error {
	start := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	lastSignature := ""

	client := &http.Client{Timeout: 15 * time.Second}
	target := strings.TrimSpace(manifestURL)

	for {
		signature := ""

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return fmt.Errorf("build %s manifest request: %w", label, err)
		}
		req.Header.Set("Origin", "http://localhost:8000")

		resp, err := client.Do(req)
		if err != nil {
			signature = "request_error"
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			_ = resp.Body.Close()
			if readErr != nil {
				signature = "read_error"
			} else {
				manifest := string(body)
				seq := strings.TrimSpace(resp.Header.Get("x-mediapackage-manifest-last-sequence"))
				cors := strings.TrimSpace(resp.Header.Get("access-control-allow-origin"))
				signature = fmt.Sprintf("status=%d seq=%s cors=%t extinf=%t", resp.StatusCode, seq, cors != "", strings.Contains(manifest, "#EXTINF"))

				if resp.StatusCode == http.StatusOK &&
					strings.Contains(manifest, "#EXTM3U") &&
					strings.Contains(manifest, "#EXTINF") &&
					(!requireCORS || cors != "") {
					pipelineLog("%s manifest ready: %s", label, target)
					return nil
				}
			}
		}

		if signature != lastSignature {
			pipelineLog("%s manifest check: %s", label, signature)
			lastSignature = signature
		}

		if time.Since(start) > timeout {
			return fmt.Errorf("timeout waiting for %s manifest to be playable at %s", label, target)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func loadChannelRequestWithReplacements(
	path string,
	replacements map[string]string,
) (medialive.CreateChannelInput, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return medialive.CreateChannelInput{}, fmt.Errorf("read channel request file: %w", err)
	}

	content := string(body)
	for placeholder, value := range replacements {
		if !strings.Contains(content, placeholder) {
			continue
		}

		if strings.TrimSpace(value) == "" {
			return medialive.CreateChannelInput{}, fmt.Errorf(
				"placeholder %s requires a value",
				placeholder,
			)
		}

		content = strings.ReplaceAll(content, placeholder, value)
	}

	var req medialive.CreateChannelInput
	if err := json.Unmarshal([]byte(content), &req); err != nil {
		return medialive.CreateChannelInput{}, fmt.Errorf("decode channel request file: %w", err)
	}

	return req, nil
}

func buildPlayerURL(originPlaybackURL, cdnPlaybackURL string) string {
	values := url.Values{}

	if strings.TrimSpace(originPlaybackURL) != "" {
		values.Set("origin", originPlaybackURL)
	}

	if strings.TrimSpace(cdnPlaybackURL) != "" {
		values.Set("cdn", cdnPlaybackURL)
	}

	base := "web/index.html"
	if len(values) == 0 {
		return base
	}

	return base + "?" + values.Encode()
}

func buildOBSSRTURL(flow aws.MediaConnectFlow, minLatencyMS int32, streamID string) string {
	if strings.TrimSpace(flow.IngestIP) == "" || flow.IngestPort <= 0 {
		return ""
	}

	latency := minLatencyMS
	if latency <= 0 {
		latency = 120
	}

	query := url.Values{}
	query.Set("mode", "caller")
	query.Set("latency", fmt.Sprintf("%d", latency))
	if strings.TrimSpace(streamID) != "" {
		query.Set("streamid", streamID)
	}

	return fmt.Sprintf("srt://%s:%d?%s", flow.IngestIP, flow.IngestPort, query.Encode())
}

func defaultDuration(v, fallback time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return fallback
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "notfound") || strings.Contains(msg, "not found") ||
		strings.Contains(msg, "no such entity")
}

func isMediaLiveInputBusyError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "is busy") || strings.Contains(msg, "conflictexception")
}

func isMediaConnectNotStandbyError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "must be in standby") && strings.Contains(msg, "delete")
}

func isMediaConnectStopNotNeededError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "in order for stop") || strings.Contains(msg, "has to be active")
}

func pipelineLog(format string, args ...any) {
	ts := time.Now().Format("15:04:05")
	_, _ = fmt.Fprintf(os.Stderr, "[pipeline %s] %s\n", ts, fmt.Sprintf(format, args...))
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ott8/internal/app"
	"ott8/internal/aws"
	"ott8/internal/config"
)

// Provision CLI is the operational entrypoint that exposes per-service status
// commands plus full pipeline run/cleanup workflows.
const (
	defaultTimeout     = 45 * time.Second
	pipelineRunTimeout = 2 * time.Hour
	defaultRegion      = "us-east-1"

	pipelineFlowName               = "ott8-flow"
	pipelineSourceName             = "obs-source"
	pipelineInputName              = "ott8-ml-input"
	pipelineMediaPackageChannelID  = "ott8-mp-channel"
	pipelineMediaPackageEndpointID = "ott8-mp-hls"
	pipelineChannelRequestFile     = "configs/channel.json"
	pipelineCloudFrontComment      = "OTT8 full pipeline distribution"
	pipelineOutputFile             = "tmp/pipeline-run.json"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 1 {
		return usageError()
	}

	switch args[0] {
	case "mediaconnect":
		return runMediaConnect(args[1:])
	case "medialive":
		return runMediaLive(args[1:])
	case "mediapackage":
		return runMediaPackage(args[1:])
	case "cloudfront":
		return runCloudFront(args[1:])
	case "pipeline":
		return runPipeline(args[1:])
	default:
		return usageError()
	}
}

func runMediaConnect(args []string) error {
	if len(args) < 1 {
		return usageError()
	}

	if args[0] != "status" {
		return usageError()
	}

	return runMediaConnectStatus(args[1:])
}

func runMediaLive(args []string) error {
	if len(args) < 2 {
		return usageError()
	}

	resource := args[0]
	action := args[1]

	if action != "status" {
		return usageError()
	}

	switch resource {
	case "input":
		return runMediaLiveInputStatus(args[2:])
	case "channel":
		return runMediaLiveChannelStatus(args[2:])
	default:
		return usageError()
	}
}

func runMediaPackage(args []string) error {
	if len(args) < 1 {
		return usageError()
	}

	if args[0] != "status" {
		return usageError()
	}

	return runMediaPackageStatus(args[1:])
}

func runCloudFront(args []string) error {
	if len(args) < 1 {
		return usageError()
	}

	if args[0] != "status" {
		return usageError()
	}

	return runCloudFrontStatus(args[1:])
}

func runPipeline(args []string) error {
	if len(args) < 1 {
		return usageError()
	}

	switch args[0] {
	case "run":
		return runPipelineRun(args[1:])
	case "cleanup":
		return runPipelineCleanup(args[1:])
	case "cleanup-orphans":
		return runPipelineCleanupOrphans(args[1:])
	default:
		return usageError()
	}
}

func runMediaConnectStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)

	var region string
	var profile string
	var flowARN string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&profile, "profile", os.Getenv("AWS_PROFILE"), "AWS profile")
	fs.StringVar(&flowARN, "flow-arn", os.Getenv("MC_FLOW_ARN"), "Flow ARN")

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildMediaConnectService(region, profile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	flow, err := svc.Status(ctx, flowARN)
	if err != nil {
		return err
	}

	return printJSON(flow)
}

func runMediaLiveInputStatus(args []string) error {
	fs := flag.NewFlagSet("input-status", flag.ContinueOnError)

	var region string
	var profile string
	var inputID string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&profile, "profile", os.Getenv("AWS_PROFILE"), "AWS profile")
	fs.StringVar(&inputID, "input-id", os.Getenv("ML_INPUT_ID"), "MediaLive input ID")

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildMediaLiveService(region, profile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	input, err := svc.InputStatus(ctx, inputID)
	if err != nil {
		return err
	}

	return printJSON(input)
}

func runMediaLiveChannelStatus(args []string) error {
	fs := flag.NewFlagSet("channel-status", flag.ContinueOnError)

	var region string
	var profile string
	var channelID string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&profile, "profile", os.Getenv("AWS_PROFILE"), "AWS profile")
	fs.StringVar(&channelID, "channel-id", os.Getenv("ML_CHANNEL_ID"), "MediaLive channel ID")

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildMediaLiveService(region, profile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	channel, err := svc.ChannelStatus(ctx, channelID)
	if err != nil {
		return err
	}

	return printJSON(channel)
}

func runMediaPackageStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)

	var region string
	var profile string
	var channelID string
	var endpointID string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&profile, "profile", os.Getenv("AWS_PROFILE"), "AWS profile")
	fs.StringVar(&channelID, "channel-id", os.Getenv("MP_CHANNEL_ID"), "MediaPackage channel ID")
	fs.StringVar(
		&endpointID,
		"endpoint-id",
		os.Getenv("MP_ENDPOINT_ID"),
		"MediaPackage endpoint ID",
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildMediaPackageService(region, profile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	resource, err := svc.Status(ctx, channelID, endpointID)
	if err != nil {
		return err
	}

	return printJSON(resource)
}

func runCloudFrontStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)

	var region string
	var profile string
	var distributionID string
	var playbackPath string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&profile, "profile", os.Getenv("AWS_PROFILE"), "AWS profile")
	fs.StringVar(
		&distributionID,
		"distribution-id",
		os.Getenv("CF_DISTRIBUTION_ID"),
		"CloudFront distribution ID",
	)
	fs.StringVar(
		&playbackPath,
		"playback-path",
		os.Getenv("CF_PLAYBACK_PATH"),
		"Playback path (example: /index.m3u8)",
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildCloudFrontService(region, profile)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	dist, err := svc.Status(ctx, distributionID, playbackPath)
	if err != nil {
		return err
	}

	return printJSON(dist)
}

func runPipelineRun(args []string) error {
	fs := flag.NewFlagSet("pipeline-run", flag.ContinueOnError)

	var region string
	var mediaLiveChannelRoleARN string
	var strict bool

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(
		&mediaLiveChannelRoleARN,
		"channel-role-arn",
		defaultString(os.Getenv("MEDIA_LIVE_ROLE_ARN"), os.Getenv("CHANNEL_ROLE_ARN")),
		"MediaLive role ARN",
	)
	// Strict mode adds runtime signal/playback checks on top of provisioning.
	fs.BoolVar(
		&strict,
		"strict",
		false,
		"Wait for input signal, playback readiness, and CloudFront deploy",
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	if strings.TrimSpace(mediaLiveChannelRoleARN) == "" {
		return errors.New("channel role ARN is required")
	}

	availabilityZone := strings.TrimSpace(os.Getenv("MC_AVAILABILITY_ZONE"))
	if availabilityZone == "" {
		availabilityZone = region + "a"
	}

	svc, err := buildPipelineService(region, os.Getenv("AWS_PROFILE"))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), pipelineRunTimeout)
	defer cancel()

	output, err := svc.Run(ctx, app.PipelineRunInput{
		MediaConnect: aws.MediaConnectCreateInput{
			Name:             pipelineFlowName,
			AvailabilityZone: availabilityZone,
			SourceName:       pipelineSourceName,
			Protocol:         "srt-listener",
			WhitelistCIDR:    "0.0.0.0/0",
			ListenerPort:     5000,
			MinLatencyMS:     120,
		},
		MediaLiveInput: aws.MediaLiveCreateInputRequest{
			Name:            pipelineInputName,
			RoleARN:         mediaLiveChannelRoleARN,
			InputType:       "MEDIACONNECT",
			NetworkLocation: "AWS",
		},
		MediaPackageChannel: aws.MediaPackageCreateChannelInput{
			ChannelID: pipelineMediaPackageChannelID,
		},
		MediaPackageEndpoint: aws.MediaPackageCreateEndpointInput{
			ChannelID:             pipelineMediaPackageChannelID,
			EndpointID:            pipelineMediaPackageEndpointID,
			ManifestName:          "index",
			SegmentDurationSecond: 6,
			PlaylistWindowSecond:  60,
		},
		MediaLiveChannelRequest: pipelineChannelRequestFile,
		MediaLiveChannelRoleARN: mediaLiveChannelRoleARN,
		CloudFrontComment:       pipelineCloudFrontComment,
		CloudFrontManifestPath:  "*.m3u8",
		CloudFrontManifestTTL:   3,
		CloudFrontSegmentTTL:    60,
		WaitForChannelRunning:   true,
		ChannelPollEvery:        10 * time.Second,
		ChannelWaitTimeout:      20 * time.Minute,
		WaitForInputActive:      strict,
		InputPollEvery:          5 * time.Second,
		InputWaitTimeout:        20 * time.Minute,
		WaitForCloudFront:       strict,
		CloudFrontPollEvery:     15 * time.Second,
		CloudFrontWaitTimeout:   45 * time.Minute,
		WaitForPlaybackReady:    strict,
		PlaybackPollEvery:       5 * time.Second,
		PlaybackWaitTimeout:     20 * time.Minute,
	})
	if err != nil {
		return err
	}

	return printJSON(output)
}

func runPipelineCleanup(args []string) error {
	fs := flag.NewFlagSet("pipeline-cleanup", flag.ContinueOnError)

	var region string
	var fromFile string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)
	fs.StringVar(&fromFile, "from-file", pipelineOutputFile, "Path to pipeline run JSON output")

	if err := fs.Parse(args); err != nil {
		return err
	}

	runOutput, err := readPipelineRunOutput(fromFile)
	if err != nil {
		return err
	}

	svc, err := buildPipelineService(region, os.Getenv("AWS_PROFILE"))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), pipelineRunTimeout)
	defer cancel()

	output, err := svc.Cleanup(ctx, app.PipelineCleanupInput{
		CloudFrontDistributionID: runOutput.CloudFront.ID,
		MediaLiveChannelID:       runOutput.MediaLiveChannel.ID,
		MediaLiveInputID:         runOutput.MediaLiveInput.ID,
		MediaPackageChannelID:    runOutput.MediaPackage.Channel.ID,
		MediaPackageEndpointID:   runOutput.MediaPackage.Endpoint.ID,
		MediaConnectFlowARN:      runOutput.MediaConnect.ARN,
		WaitForCloudFrontDelete:  true,
		CloudFrontPollEvery:      15 * time.Second,
		CloudFrontWaitTimeout:    45 * time.Minute,
	})
	if err != nil {
		_ = printJSON(output)
		return fmt.Errorf("cleanup finished with errors: %w", err)
	}

	return printJSON(output)
}

func runPipelineCleanupOrphans(args []string) error {
	fs := flag.NewFlagSet("pipeline-cleanup-orphans", flag.ContinueOnError)

	var region string

	fs.StringVar(
		&region,
		"region",
		defaultString(os.Getenv("AWS_REGION"), defaultRegion),
		"AWS region",
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	svc, err := buildPipelineService(region, os.Getenv("AWS_PROFILE"))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), pipelineRunTimeout)
	defer cancel()

	output, err := svc.CleanupOrphans(ctx, app.OrphanCleanupInput{
		Prefix:                  "ott8",
		DryRun:                  false,
		WaitForCloudFrontDelete: true,
		CloudFrontPollEvery:     15 * time.Second,
		CloudFrontWaitTimeout:   45 * time.Minute,
		ChannelPollEvery:        10 * time.Second,
		ChannelWaitTimeout:      20 * time.Minute,
	})
	if err != nil {
		_ = printJSON(output)
		return fmt.Errorf("orphan cleanup finished with errors: %w", err)
	}

	return printJSON(output)
}

func buildMediaConnectService(region, profile string) (*app.MediaConnectService, error) {
	cfg, err := config.ResolveAWS(region, profile)
	if err != nil {
		return nil, err
	}

	client, err := aws.NewMediaConnectClient(context.Background(), cfg.Region, cfg.Profile)
	if err != nil {
		return nil, err
	}

	store := aws.NewMediaConnectStore(client)
	return app.NewMediaConnectService(store), nil
}

func buildMediaLiveService(region, profile string) (*app.MediaLiveService, error) {
	cfg, err := config.ResolveAWS(region, profile)
	if err != nil {
		return nil, err
	}

	client, err := aws.NewMediaLiveClient(context.Background(), cfg.Region, cfg.Profile)
	if err != nil {
		return nil, err
	}

	store := aws.NewMediaLiveStore(client)
	return app.NewMediaLiveService(store), nil
}

func buildMediaPackageService(region, profile string) (*app.MediaPackageService, error) {
	cfg, err := config.ResolveAWS(region, profile)
	if err != nil {
		return nil, err
	}

	client, err := aws.NewMediaPackageClient(context.Background(), cfg.Region, cfg.Profile)
	if err != nil {
		return nil, err
	}

	store := aws.NewMediaPackageStore(client)
	return app.NewMediaPackageService(store), nil
}

func buildCloudFrontService(region, profile string) (*app.CloudFrontService, error) {
	cfg, err := config.ResolveAWS(region, profile)
	if err != nil {
		return nil, err
	}

	client, err := aws.NewCloudFrontClient(context.Background(), cfg.Profile)
	if err != nil {
		return nil, err
	}

	store := aws.NewCloudFrontStore(client)
	return app.NewCloudFrontService(store), nil
}

func buildPipelineService(region, profile string) (*app.PipelineService, error) {
	mediaConnectService, err := buildMediaConnectService(region, profile)
	if err != nil {
		return nil, err
	}

	mediaLiveService, err := buildMediaLiveService(region, profile)
	if err != nil {
		return nil, err
	}

	mediaPackageService, err := buildMediaPackageService(region, profile)
	if err != nil {
		return nil, err
	}

	cloudFrontService, err := buildCloudFrontService(region, profile)
	if err != nil {
		return nil, err
	}

	return app.NewPipelineService(
		mediaConnectService,
		mediaLiveService,
		mediaPackageService,
		cloudFrontService,
	), nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func usageError() error {
	return errors.New(
		`usage:
  provision mediaconnect status --region us-east-1 --flow-arn arn:aws:mediaconnect:...

  provision medialive input status --region us-east-1 --input-id 1234567
  provision medialive channel status --region us-east-1 --channel-id 9876543

  provision mediapackage status --region us-east-1 --channel-id ott8-channel --endpoint-id ott8-hls

  provision cloudfront status --region us-east-1 --distribution-id E123ABC456DEF

  provision pipeline run --region us-east-1 --channel-role-arn arn:aws:iam::123456789012:role/MediaLiveAccessRole
  provision pipeline run --region us-east-1 --channel-role-arn arn:aws:iam::123456789012:role/MediaLiveAccessRole --strict
  provision pipeline cleanup --region us-east-1 --from-file tmp/pipeline-run.json
  provision pipeline cleanup-orphans --region us-east-1`,
	)
}

func readPipelineRunOutput(path string) (app.PipelineRunOutput, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return app.PipelineRunOutput{}, fmt.Errorf("read pipeline output file: %w", err)
	}

	var output app.PipelineRunOutput
	if err := json.Unmarshal(body, &output); err != nil {
		return app.PipelineRunOutput{}, fmt.Errorf("decode pipeline output file: %w", err)
	}

	return output, nil
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

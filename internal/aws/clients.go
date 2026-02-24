package aws

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/mediaconnect"
	"github.com/aws/aws-sdk-go-v2/service/medialive"
	"github.com/aws/aws-sdk-go-v2/service/mediapackage"
)

// Client constructors centralize AWS SDK config loading so all services use the
// same region/profile resolution behavior.
func NewMediaConnectClient(
	ctx context.Context,
	region, profile string,
) (*mediaconnect.Client, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
	}

	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return mediaconnect.NewFromConfig(cfg), nil
}

func NewMediaLiveClient(ctx context.Context, region, profile string) (*medialive.Client, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
	}

	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return medialive.NewFromConfig(cfg), nil
}

func NewMediaPackageClient(
	ctx context.Context,
	region, profile string,
) (*mediapackage.Client, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
	}

	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return mediapackage.NewFromConfig(cfg), nil
}

func NewCloudFrontClient(ctx context.Context, profile string) (*cloudfront.Client, error) {
	opts := make([]func(*config.LoadOptions) error, 0, 1)
	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return cloudfront.NewFromConfig(cfg), nil
}

package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	pathpkg "path"
	"strings"

	sdkaws "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront/types"

	"ott8/internal/aws"
)

// CloudFrontService translates MediaPackage playback URLs into CloudFront origin
// settings and manages distribution lifecycle constraints.

type CloudFrontService struct {
	store *aws.CloudFrontStore
}

func NewCloudFrontService(store *aws.CloudFrontStore) *CloudFrontService {
	return &CloudFrontService{store: store}
}

func (s *CloudFrontService) Apply(
	ctx context.Context,
	originURL string,
	comment string,
	manifestPathPattern string,
	manifestTTLSeconds int64,
	segmentTTLSeconds int64,
) (aws.CloudFrontDistribution, error) {
	originDomain, originPath, playbackPath, err := parseMediaPackageURL(originURL)
	if err != nil {
		return aws.CloudFrontDistribution{}, err
	}

	return s.store.CreateDistribution(ctx, aws.CloudFrontCreateDistributionInput{
		OriginDomain:         originDomain,
		OriginPath:           originPath,
		PlaybackPath:         playbackPath,
		Comment:              comment,
		ManifestPathPattern:  manifestPathPattern,
		ManifestTTLSeconds:   manifestTTLSeconds,
		SegmentTTLSeconds:    segmentTTLSeconds,
		PriceClass:           types.PriceClassPriceClass100,
		ViewerProtocolPolicy: types.ViewerProtocolPolicyRedirectToHttps,
	})
}

func (s *CloudFrontService) Status(
	ctx context.Context,
	distributionID, playbackPath string,
) (aws.CloudFrontDistribution, error) {
	if strings.TrimSpace(distributionID) == "" {
		return aws.CloudFrontDistribution{}, errors.New("distribution ID is required")
	}

	return s.store.DescribeDistribution(ctx, distributionID, playbackPath)
}

func (s *CloudFrontService) Delete(ctx context.Context, distributionID string) error {
	if strings.TrimSpace(distributionID) == "" {
		return errors.New("distribution ID is required")
	}

	cfg, etag, err := s.store.GetDistributionConfig(ctx, distributionID)
	if err != nil {
		return err
	}

	if cfg == nil {
		return errors.New("distribution config was empty")
	}

	if sdkaws.ToBool(cfg.Enabled) {
		// cloudFront requires a disable-and-deploy phase before final deletion.
		cfg.Enabled = sdkaws.Bool(false)
		if _, err := s.store.UpdateDistributionConfig(ctx, distributionID, cfg, etag, ""); err != nil {
			return err
		}

		return errors.New(
			"distribution disabled; wait until status is Deployed, then run delete again",
		)
	}

	dist, err := s.store.DescribeDistribution(ctx, distributionID, "")
	if err != nil {
		return err
	}

	if !strings.EqualFold(dist.Status, "Deployed") {
		return fmt.Errorf(
			"distribution status is %q; wait for Deployed and run delete again",
			dist.Status,
		)
	}

	_, etag, err = s.store.GetDistributionConfig(ctx, distributionID)
	if err != nil {
		return err
	}

	return s.store.DeleteDistribution(ctx, distributionID, etag)
}

func (s *CloudFrontService) ListDistributions(
	ctx context.Context,
) ([]aws.CloudFrontDistribution, error) {
	return s.store.ListDistributions(ctx)
}

func parseMediaPackageURL(raw string) (originDomain, originPath, playbackPath string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", "", fmt.Errorf("invalid origin URL: %w", err)
	}

	if strings.TrimSpace(u.Hostname()) == "" {
		return "", "", "", errors.New("origin URL host is required")
	}

	path := strings.TrimSpace(u.Path)
	if path == "" || path == "/" {
		return "", "", "", errors.New("origin URL must include a manifest path")
	}

	manifestName := pathpkg.Base(path)
	if strings.TrimSpace(manifestName) == "" || manifestName == "." || manifestName == "/" {
		return "", "", "", errors.New("could not detect manifest name from origin URL")
	}

	originDomain = u.Hostname()
	// origin path is the parent folder; playback path is the manifest file name.
	originPath = pathpkg.Dir(path)
	if originPath == "." || originPath == "/" {
		originPath = ""
	}

	playbackPath = "/" + manifestName
	return originDomain, originPath, playbackPath, nil
}

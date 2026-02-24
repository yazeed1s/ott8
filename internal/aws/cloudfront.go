package aws

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdkaws "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
)

// CloudFrontStore wraps distribution CRUD/config updates and applies cache/CORS
// defaults suitable for HLS manifests and segments.
type CloudFrontCreateDistributionInput struct {
	OriginDomain         string
	OriginPath           string
	PlaybackPath         string
	Comment              string
	ManifestPathPattern  string
	ManifestTTLSeconds   int64
	SegmentTTLSeconds    int64
	PriceClass           cftypes.PriceClass
	ViewerProtocolPolicy cftypes.ViewerProtocolPolicy
}

const managedSimpleCORSPolicyID = "60669652-455b-4ae9-85a4-c4c02393f86c"

type CloudFrontDistribution struct {
	ID           string `json:"id,omitempty"`
	ARN          string `json:"arn,omitempty"`
	DomainName   string `json:"domain_name,omitempty"`
	Status       string `json:"status,omitempty"`
	Comment      string `json:"comment,omitempty"`
	Enabled      bool   `json:"enabled"`
	ETag         string `json:"etag,omitempty"`
	OriginDomain string `json:"origin_domain,omitempty"`
	OriginPath   string `json:"origin_path,omitempty"`
	PlaybackPath string `json:"playback_path,omitempty"`
	PlaybackURL  string `json:"playback_url,omitempty"`
}

type CloudFrontStore struct {
	client *cloudfront.Client
}

func NewCloudFrontStore(client *cloudfront.Client) *CloudFrontStore {
	return &CloudFrontStore{client: client}
}

func (s *CloudFrontStore) CreateDistribution(
	ctx context.Context,
	in CloudFrontCreateDistributionInput,
) (CloudFrontDistribution, error) {
	cfg := buildDistributionConfig(in)

	out, err := s.client.CreateDistribution(ctx, &cloudfront.CreateDistributionInput{
		DistributionConfig: cfg,
	})
	if err != nil {
		return CloudFrontDistribution{}, err
	}

	return mapDistribution(out.Distribution, sdkaws.ToString(out.ETag), in.PlaybackPath), nil
}

func (s *CloudFrontStore) DescribeDistribution(
	ctx context.Context,
	distributionID, playbackPath string,
) (CloudFrontDistribution, error) {
	out, err := s.client.GetDistribution(ctx, &cloudfront.GetDistributionInput{
		Id: sdkaws.String(distributionID),
	})
	if err != nil {
		return CloudFrontDistribution{}, err
	}

	return mapDistribution(out.Distribution, sdkaws.ToString(out.ETag), playbackPath), nil
}

func (s *CloudFrontStore) ListDistributions(ctx context.Context) ([]CloudFrontDistribution, error) {
	in := &cloudfront.ListDistributionsInput{}
	out := make([]CloudFrontDistribution, 0)

	for {
		page, err := s.client.ListDistributions(ctx, in)
		if err != nil {
			return nil, err
		}

		if page.DistributionList == nil {
			return out, nil
		}

		for _, item := range page.DistributionList.Items {
			out = append(out, mapDistributionSummary(item))
		}

		if !sdkaws.ToBool(page.DistributionList.IsTruncated) {
			return out, nil
		}

		nextMarker := sdkaws.ToString(page.DistributionList.NextMarker)
		if strings.TrimSpace(nextMarker) == "" {
			return out, nil
		}

		in.Marker = sdkaws.String(nextMarker)
	}
}

func (s *CloudFrontStore) GetDistributionConfig(
	ctx context.Context,
	distributionID string,
) (*cftypes.DistributionConfig, string, error) {
	out, err := s.client.GetDistributionConfig(ctx, &cloudfront.GetDistributionConfigInput{
		Id: sdkaws.String(distributionID),
	})
	if err != nil {
		return nil, "", err
	}

	return out.DistributionConfig, sdkaws.ToString(out.ETag), nil
}

func (s *CloudFrontStore) UpdateDistributionConfig(
	ctx context.Context,
	distributionID string,
	cfg *cftypes.DistributionConfig,
	etag string,
	playbackPath string,
) (CloudFrontDistribution, error) {
	out, err := s.client.UpdateDistribution(ctx, &cloudfront.UpdateDistributionInput{
		Id:                 sdkaws.String(distributionID),
		DistributionConfig: cfg,
		IfMatch:            sdkaws.String(etag),
	})
	if err != nil {
		return CloudFrontDistribution{}, err
	}

	return mapDistribution(out.Distribution, sdkaws.ToString(out.ETag), playbackPath), nil
}

func (s *CloudFrontStore) DeleteDistribution(
	ctx context.Context,
	distributionID, etag string,
) error {
	_, err := s.client.DeleteDistribution(ctx, &cloudfront.DeleteDistributionInput{
		Id:      sdkaws.String(distributionID),
		IfMatch: sdkaws.String(etag),
	})
	return err
}

func buildDistributionConfig(in CloudFrontCreateDistributionInput) *cftypes.DistributionConfig {
	const originID = "mediapackage-origin"

	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		comment = "OTT8 MediaPackage distribution"
	}

	priceClass := in.PriceClass
	if priceClass == "" {
		priceClass = cftypes.PriceClassPriceClass100
	}

	viewerProtocolPolicy := in.ViewerProtocolPolicy
	if viewerProtocolPolicy == "" {
		viewerProtocolPolicy = cftypes.ViewerProtocolPolicyRedirectToHttps
	}

	manifestTTL := in.ManifestTTLSeconds
	if manifestTTL <= 0 {
		manifestTTL = 3
	}

	segmentTTL := in.SegmentTTLSeconds
	if segmentTTL <= 0 {
		segmentTTL = 60
	}

	manifestPattern := strings.TrimSpace(in.ManifestPathPattern)
	if manifestPattern == "" {
		manifestPattern = "*.m3u8"
	}

	allowedMethods := readOnlyAllowedMethods()
	forwardedValues := noForwardedValues()

	origins := []cftypes.Origin{
		{
			Id:         sdkaws.String(originID),
			DomainName: sdkaws.String(in.OriginDomain),
			OriginPath: sdkaws.String(in.OriginPath),
			CustomOriginConfig: &cftypes.CustomOriginConfig{
				HTTPPort:             sdkaws.Int32(80),
				HTTPSPort:            sdkaws.Int32(443),
				OriginProtocolPolicy: cftypes.OriginProtocolPolicyHttpsOnly,
				OriginSslProtocols: &cftypes.OriginSslProtocols{
					Quantity: sdkaws.Int32(1),
					Items: []cftypes.SslProtocol{
						cftypes.SslProtocolTLSv12,
					},
				},
			},
		},
	}

	return &cftypes.DistributionConfig{
		CallerReference: sdkaws.String(fmt.Sprintf("ott8-%d", time.Now().UnixNano())),
		Comment:         sdkaws.String(comment),
		Enabled:         sdkaws.Bool(true),
		HttpVersion:     cftypes.HttpVersionHttp2,
		IsIPV6Enabled:   sdkaws.Bool(true),
		Origins: &cftypes.Origins{
			Quantity: sdkaws.Int32(int32(len(origins))),
			Items:    origins,
		},
		DefaultCacheBehavior: &cftypes.DefaultCacheBehavior{
			TargetOriginId:       sdkaws.String(originID),
			ViewerProtocolPolicy: viewerProtocolPolicy,
			AllowedMethods:       allowedMethods,
			ForwardedValues:      forwardedValues,
			ResponseHeadersPolicyId: sdkaws.String(
				managedSimpleCORSPolicyID,
			),
			MinTTL:     sdkaws.Int64(0),
			DefaultTTL: sdkaws.Int64(segmentTTL),
			MaxTTL:     sdkaws.Int64(maxTTL(segmentTTL, manifestTTL)),
		},
		CacheBehaviors: &cftypes.CacheBehaviors{
			Quantity: sdkaws.Int32(1),
			Items: []cftypes.CacheBehavior{
				{
					// Keep manifest cache short so playlist updates propagate quickly.
					PathPattern:          sdkaws.String(manifestPattern),
					TargetOriginId:       sdkaws.String(originID),
					ViewerProtocolPolicy: viewerProtocolPolicy,
					AllowedMethods:       allowedMethods,
					ForwardedValues:      forwardedValues,
					ResponseHeadersPolicyId: sdkaws.String(
						managedSimpleCORSPolicyID,
					),
					MinTTL:     sdkaws.Int64(0),
					DefaultTTL: sdkaws.Int64(manifestTTL),
					MaxTTL:     sdkaws.Int64(manifestTTL),
				},
			},
		},
		Restrictions: &cftypes.Restrictions{
			GeoRestriction: &cftypes.GeoRestriction{
				RestrictionType: cftypes.GeoRestrictionTypeNone,
				Quantity:        sdkaws.Int32(0),
			},
		},
		ViewerCertificate: &cftypes.ViewerCertificate{
			CloudFrontDefaultCertificate: sdkaws.Bool(true),
		},
		PriceClass: priceClass,
	}
}

func readOnlyAllowedMethods() *cftypes.AllowedMethods {
	return &cftypes.AllowedMethods{
		Quantity: sdkaws.Int32(2),
		Items: []cftypes.Method{
			cftypes.MethodGet,
			cftypes.MethodHead,
		},
		CachedMethods: &cftypes.CachedMethods{
			Quantity: sdkaws.Int32(2),
			Items: []cftypes.Method{
				cftypes.MethodGet,
				cftypes.MethodHead,
			},
		},
	}
}

func noForwardedValues() *cftypes.ForwardedValues {
	return &cftypes.ForwardedValues{
		QueryString: sdkaws.Bool(false),
		Cookies: &cftypes.CookiePreference{
			Forward: cftypes.ItemSelectionNone,
		},
		Headers: &cftypes.Headers{
			Quantity: sdkaws.Int32(0),
		},
	}
}

func maxTTL(a, b int64) int64 {
	if a >= b {
		return a
	}
	return b
}

func mapDistribution(dist *cftypes.Distribution, etag, playbackPath string) CloudFrontDistribution {
	if dist == nil {
		return CloudFrontDistribution{}
	}

	out := CloudFrontDistribution{
		ID:         sdkaws.ToString(dist.Id),
		ARN:        sdkaws.ToString(dist.ARN),
		DomainName: sdkaws.ToString(dist.DomainName),
		Status:     sdkaws.ToString(dist.Status),
		ETag:       etag,
	}

	if dist.DistributionConfig != nil {
		out.Enabled = sdkaws.ToBool(dist.DistributionConfig.Enabled)
		out.Comment = sdkaws.ToString(dist.DistributionConfig.Comment)

		if dist.DistributionConfig.Origins != nil &&
			len(dist.DistributionConfig.Origins.Items) > 0 {
			origin := dist.DistributionConfig.Origins.Items[0]
			out.OriginDomain = sdkaws.ToString(origin.DomainName)
			out.OriginPath = sdkaws.ToString(origin.OriginPath)
		}
	}

	trimmedPlaybackPath := strings.TrimSpace(playbackPath)
	if trimmedPlaybackPath != "" {
		if !strings.HasPrefix(trimmedPlaybackPath, "/") {
			trimmedPlaybackPath = "/" + trimmedPlaybackPath
		}

		out.PlaybackPath = trimmedPlaybackPath
		if out.DomainName != "" {
			out.PlaybackURL = "https://" + out.DomainName + trimmedPlaybackPath
		}
	}

	return out
}

func mapDistributionSummary(dist cftypes.DistributionSummary) CloudFrontDistribution {
	out := CloudFrontDistribution{
		ID:         sdkaws.ToString(dist.Id),
		ARN:        sdkaws.ToString(dist.ARN),
		DomainName: sdkaws.ToString(dist.DomainName),
		Status:     sdkaws.ToString(dist.Status),
		Comment:    sdkaws.ToString(dist.Comment),
		Enabled:    sdkaws.ToBool(dist.Enabled),
	}

	if dist.Origins != nil && len(dist.Origins.Items) > 0 {
		origin := dist.Origins.Items[0]
		out.OriginDomain = sdkaws.ToString(origin.DomainName)
		out.OriginPath = sdkaws.ToString(origin.OriginPath)
	}

	return out
}

package config

import (
	"errors"
	"strings"
)

// ResolveAWS normalizes CLI/env AWS options and enforces the minimum required
// configuration before any service client is built.
type AWS struct {
	Region  string
	Profile string
}

func ResolveAWS(region, profile string) (AWS, error) {
	resolved := AWS{
		Region:  strings.TrimSpace(region),
		Profile: strings.TrimSpace(profile),
	}

	if resolved.Region == "" {
		return AWS{}, errors.New("missing AWS region: pass --region or set AWS_REGION")
	}

	return resolved, nil
}

package utils

import sdkaws "github.com/aws/aws-sdk-go-v2/aws"

// Shared pointer/value helpers for AWS SDK request/response mapping to keep
// store code compact and consistent.
func OptionalString(v string) *string {
	if v == "" {
		return nil
	}
	return sdkaws.String(v)
}

func OptionalInt32(v int32) *int32 {
	if v <= 0 {
		return nil
	}
	return sdkaws.Int32(v)
}

func StringValue(v string) *string {
	return sdkaws.String(v)
}

func Int32Value(v int32) *int32 {
	return sdkaws.Int32(v)
}

func ToString(v *string) string {
	if v == nil {
		return ""
	}
	return sdkaws.ToString(v)
}

func ToInt32(v *int32) int32 {
	if v == nil {
		return 0
	}
	return sdkaws.ToInt32(v)
}

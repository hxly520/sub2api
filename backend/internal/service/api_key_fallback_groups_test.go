package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateFallbackGroupIDList(t *testing.T) {
	tests := []struct {
		name string
		ids  []int64
		want bool
	}{
		{name: "empty remains legacy behavior", ids: nil},
		{name: "up to four ordered IDs", ids: []int64{2, 3, 4, 5}},
		{name: "too many", ids: []int64{2, 3, 4, 5, 6}, want: true},
		{name: "non-positive", ids: []int64{2, 0}, want: true},
		{name: "duplicate", ids: []int64{2, 3, 2}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFallbackGroupIDList(tt.ids)
			if tt.want {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestAPIKeyAuthSnapshotFallbackGroupsRoundTrip(t *testing.T) {
	svc := &APIKeyService{}
	key := &APIKey{
		ID: 1, UserID: 2, Key: "sk-test", GroupID: int64Ptr(10),
		FallbackGroupIDs: []int64{11, 12, 13},
		User:             &User{ID: 2, Status: StatusActive},
	}
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	require.Equal(t, []int64{11, 12, 13}, snapshot.FallbackGroupIDs)
	restored := svc.snapshotToAPIKey(key.Key, snapshot)
	require.Equal(t, []int64{11, 12, 13}, restored.FallbackGroupIDs)

	// The cache snapshot owns its slice; mutating it cannot change the source key.
	snapshot.FallbackGroupIDs[0] = 99
	require.Equal(t, []int64{11, 12, 13}, key.FallbackGroupIDs)
}

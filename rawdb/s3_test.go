package rawdb

import (
	"errors"
	"net/http"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/aws/aws-sdk-go/service/s3/s3iface"
	"github.com/stretchr/testify/require"
)

type bucketClient struct {
	s3iface.S3API
	headErrors map[string]error
	createErr  error
	checked    []string
	created    []string
}

func (c *bucketClient) HeadBucket(in *s3.HeadBucketInput) (*s3.HeadBucketOutput, error) {
	name := aws.StringValue(in.Bucket)
	c.checked = append(c.checked, name)
	return nil, c.headErrors[name]
}

func (c *bucketClient) CreateBucket(in *s3.CreateBucketInput) (*s3.CreateBucketOutput, error) {
	name := aws.StringValue(in.Bucket)
	c.created = append(c.created, name)
	if c.createErr == nil {
		delete(c.headErrors, name)
	}
	return nil, c.createErr
}

func TestCreateS3Bucket(t *testing.T) {
	client := &bucketClient{headErrors: map[string]error{
		"test-tx-meta-bucket": awserr.NewRequestFailure(awserr.New("NotFound", "", nil), http.StatusNotFound, ""),
		"test-task-bucket":    awserr.New(s3.ErrCodeNoSuchBucket, "", nil),
	}}

	require.NoError(t, createS3Bucket(client, "Test"))
	// Keep the v1.0.19 layout, including lowercased legacy bucket names.
	want := []string{
		"test-chunk-bucket", "test-tx-data-end-offset-bucket", "test-tx-meta-bucket", "test-constants-bucket",
		"test-task-pending-pool-bucket", "test-task-bucket", "test-bundle-item-binary", "test-bundle-item-meta",
		"test-bundle-wait-parse-arid-bucket", "test-bundle-arid-to-itemids-bucket",
	}
	require.ElementsMatch(t, want, client.checked)
	require.ElementsMatch(t, []string{"test-tx-meta-bucket", "test-task-bucket"}, client.created)

	// A restart should need only HeadBucket, even without permission to create.
	client.checked, client.created = nil, nil
	client.createErr = awserr.New("AccessDenied", "", nil)
	require.NoError(t, createS3Bucket(client, "Test"))
	require.ElementsMatch(t, want, client.checked)
	require.Empty(t, client.created)
}

func TestCreateS3BucketHeadFailure(t *testing.T) {
	const name = "test-chunk-bucket"
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"forbidden", awserr.NewRequestFailure(awserr.New("Forbidden", "", nil), http.StatusForbidden, "")},
		{"wrong region", awserr.NewRequestFailure(awserr.New("BucketRegionError", "", nil), http.StatusMovedPermanently, "")},
		{"network", errors.New("connection timed out")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &bucketClient{headErrors: map[string]error{name: tc.err}}
			err := createS3Bucket(client, "test")
			require.ErrorIs(t, err, tc.err)
			require.ErrorContains(t, err, name)
			require.Empty(t, client.created)
		})
	}
}

func TestCreateS3BucketConflict(t *testing.T) {
	const name = "test-chunk-bucket"
	client := &bucketClient{
		headErrors: map[string]error{name: awserr.New("NotFound", "", nil)},
		createErr:  awserr.New(s3.ErrCodeBucketAlreadyOwnedByYou, "", nil),
	}
	require.NoError(t, createS3Bucket(client, "test"))
	require.Equal(t, []string{name}, client.created)

	client.createErr = awserr.New(s3.ErrCodeBucketAlreadyExists, "", nil)
	err := createS3Bucket(client, "test")
	require.ErrorIs(t, err, client.createErr)
	require.ErrorContains(t, err, name)
}

type pagedBucket struct {
	s3iface.S3API
}

func (p pagedBucket) ListObjectsV2Pages(input *s3.ListObjectsV2Input, visit func(*s3.ListObjectsV2Output, bool) bool) error {
	for i, key := range []string{"task1", "task2"} {
		if !visit(&s3.ListObjectsV2Output{Contents: []*s3.Object{{Key: aws.String(key)}}}, i == 1) {
			break
		}
	}
	return nil
}

func TestS3PendingPages(t *testing.T) {
	db := &S3DB{s3Api: pagedBucket{}}
	ids, err := db.GetAllKey("task-pending-pool-bucket")
	require.NoError(t, err)
	require.Equal(t, []string{"task1", "task2"}, ids)
}

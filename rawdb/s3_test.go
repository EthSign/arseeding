package rawdb

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/aws/aws-sdk-go/service/s3/s3iface"
	"github.com/stretchr/testify/require"
)

func TestS3Credentials(t *testing.T) {
	// Isolate the SDK from the developer's AWS profile and instance metadata.
	for _, name := range []string{
		"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY",
		"AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_WEB_IDENTITY_TOKEN_FILE",
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN", "AWS_CA_BUNDLE",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	t.Run("no credentials available", func(t *testing.T) {
		endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("unexpected unsigned S3 request")
		}))
		defer endpoint.Close()
		_, err := NewS3DB("", "", "us-east-1", "test", endpoint.URL)
		require.ErrorContains(t, err, "NoCredentialProviders")
	})

	for _, tc := range []struct {
		name, access, secret string
		invalid              bool
	}{
		{"task role", "", "", false},
		{"static keys override role", "explicit", "test-secret", false},
		{"missing secret", "explicit", "", true},
		{"missing access key", "", "test-secret", true},
		{"blank secret", "explicit", " ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fetches, requests atomic.Int32
			creds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := fetches.Add(1)
				fmt.Fprintf(w, `{"AccessKeyId":"role%d","SecretAccessKey":"test-secret","Token":"token%d","Expiration":"%s"}`,
					n, n, time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
			}))
			defer creds.Close()
			t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", creds.URL)

			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				key, token := "explicit", ""
				if tc.access == "" && tc.secret == "" {
					key, token = "role1", "token1"
					if r.Method == http.MethodPut {
						key, token = "role2", "token2"
					}
				}
				if !strings.Contains(r.Header.Get("Authorization"), "Credential="+key+"/") ||
					r.Header.Get("X-Amz-Security-Token") != token {
					t.Errorf("unexpected credentials on %s", r.Method)
				}
			}))
			defer endpoint.Close()

			db, err := NewS3DB(tc.access, tc.secret, "us-east-1", "test", endpoint.URL)
			if tc.invalid {
				require.ErrorContains(t, err, "S3_ACC_KEY")
				require.ErrorContains(t, err, "S3_SECRET_KEY")
				require.Zero(t, fetches.Load())
				require.Zero(t, requests.Load())
				return
			}
			require.NoError(t, err)
			defer db.Close()
			if tc.access == "" {
				// Force renewal without waiting for the temporary credentials to expire.
				db.s3Api.(*s3.S3).Config.Credentials.Expire()
			}
			require.NoError(t, db.Put("task-bucket", "item", []byte("test")))
			if tc.access == "" {
				require.Equal(t, int32(2), fetches.Load())
			} else {
				require.Zero(t, fetches.Load())
			}
		})
	}
}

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

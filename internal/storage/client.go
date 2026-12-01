package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type Client struct {
	client    *s3.Client
	preSigner *s3.PresignClient
	bucket    string
}

var ErrNotFound = errors.New("Storage: head: object not found")

type R2Config struct {
	AccountID    string
	AccessKey    string
	AccessSecret string
	Bucket       string
}

func NewClient(ctx context.Context, cfg R2Config) (*Client, error) {
	R2Cfg, err := config.LoadDefaultConfig(ctx,
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.AccessSecret, "")),
		config.WithRegion("auto"),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to load R2 config: %w", err)
	}

	client := s3.NewFromConfig(R2Cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.AccountID))
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})

	presignClient := s3.NewPresignClient(client)

	return &Client{
		client:    client,
		preSigner: presignClient,
		bucket:    cfg.Bucket,
	}, nil
}

func (c *Client) PresignUpload(ctx context.Context, key string, contentType string, contentLength int64, expiry time.Duration) (string, error) {
	if c.bucket == "" {
		return "", errors.New("storage bucket is not configured")
	}

	presignResult, err := c.preSigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(contentLength),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("presignUpload: %w", err)
	}
	return presignResult.URL, nil
}

func (c *Client) HeadObject(ctx context.Context, key string) (ContentLength int64, ContentType string, err error) {
	out, err := c.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})

	if err != nil {
		if isNotFound(err) {
			return 0, "", ErrNotFound
		}

		return 0, "", fmt.Errorf("storage: head %q: %w", key, err)
	}

	if out.ContentLength != nil {
		ContentLength = *out.ContentLength
	}

	if out.ContentType != nil {
		ContentType = *out.ContentType
	}

	return ContentLength, ContentType, nil
}

func isNotFound(err error) bool {
	var nf *types.NotFound
	if errors.As(err, &nf) {
		return true
	}

	var respErr *awshttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}

	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "NotFound", "NoSuchKey":
			return true
		}
	}

	return false
}

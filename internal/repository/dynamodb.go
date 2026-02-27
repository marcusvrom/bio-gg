package repository

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/marcusvrom/bio-gg/internal/config"
)

// DynamoClient wraps the AWS DynamoDB client and carries the table name,
// keeping all DynamoDB concerns isolated inside this package.
type DynamoClient struct {
	client    *dynamodb.Client
	tableName string
}

// NewDynamoClient builds a DynamoDB client.
//
// Local dev:  connects to DynamoDB Local via cfg.DynamoDBEndpoint using
//             static (fake) credentials so the SDK doesn't look for real ones.
// Production: cfg.DynamoDBEndpoint is empty, the SDK resolves the real endpoint
//             and uses the credentials chain (IAM role / env vars / ~/.aws).
func NewDynamoClient(cfg *config.Config) (*DynamoClient, error) {
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.AWSRegion),
	}

	// In local mode we use static credentials so the SDK never tries to hit
	// the EC2 metadata endpoint or ~/.aws – avoids timeouts in CI / Docker.
	if cfg.Env == "local" {
		opts = append(opts,
			awsconfig.WithCredentialsProvider(
				credentials.NewStaticCredentialsProvider("local", "local", ""),
			),
		)
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	// BaseEndpoint overrides the endpoint for local DynamoDB (Docker container).
	// When empty the SDK uses the real AWS endpoint.
	//
	// HTTPClient with a short dial timeout: when DynamoDB Local is not running,
	// the SDK normally retries with exponential backoff (~15s total).  A 3-second
	// timeout per attempt makes the failure obvious and immediate instead of
	// appearing frozen.
	dynamoOpts := []func(*dynamodb.Options){
		func(o *dynamodb.Options) {
			o.HTTPClient = &http.Client{Timeout: 3 * time.Second}
		},
	}
	if cfg.DynamoDBEndpoint != "" {
		dynamoOpts = append(dynamoOpts, func(o *dynamodb.Options) {
			o.BaseEndpoint = aws.String(cfg.DynamoDBEndpoint)
		})
	}

	client := dynamodb.NewFromConfig(awsCfg, dynamoOpts...)

	return &DynamoClient{
		client:    client,
		tableName: cfg.TableName,
	}, nil
}

// Client exposes the underlying *dynamodb.Client for operations that need it
// directly (e.g. the health check).
func (d *DynamoClient) Client() *dynamodb.Client {
	return d.client
}

// TableName returns the configured DynamoDB table name.
func (d *DynamoClient) TableName() string {
	return d.tableName
}

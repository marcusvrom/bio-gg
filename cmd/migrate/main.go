// migrate creates (or verifies) the Bio.gg Single Table in DynamoDB Local.
// Run with: go run ./cmd/migrate
package main

import (
	"context"
	"errors"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/joho/godotenv"

	"github.com/marcusvrom/bio-gg/internal/config"
	"github.com/marcusvrom/bio-gg/internal/repository"
)

func main() {
	// Load .env if present — allows `make migrate` to work without
	// manually exporting variables in the shell first.
	_ = godotenv.Load()

	cfg := config.Load()

	db, err := repository.NewDynamoClient(cfg)
	if err != nil {
		log.Fatalf("dynamodb init: %v", err)
	}

	if err := createTable(db.Client(), cfg.TableName); err != nil {
		log.Fatalf("create table: %v", err)
	}

	log.Printf("table %q is ready", cfg.TableName)
}

// createTable creates the Bio.gg Single Table.
//
// Schema (Single Table Design):
//
//	PK          | SK                               | Entity
//	────────────────────────────────────────────────────────────
//	USER#alice  | PROFILE#alice                    | UserProfile
//	USER#alice  | LINK#twitter                     | UserLink
//	USER#alice  | LINK#riot                        | RiotIntegration
//	USER#alice  | COMMENT#<RFC3339>#<ulid>         | Comment
func createTable(client *dynamodb.Client, tableName string) error {
	_, err := client.CreateTable(context.Background(), &dynamodb.CreateTableInput{
		TableName: aws.String(tableName),

		// Only key attributes are defined here.
		// All other attributes are schema-less (NoSQL FTW).
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("PK"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("SK"), AttributeType: types.ScalarAttributeTypeS},
		},

		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("PK"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("SK"), KeyType: types.KeyTypeRange},
		},

		// PAY_PER_REQUEST → no capacity planning needed for dev/MVP.
		// Switch to PROVISIONED + auto-scaling before production launch.
		BillingMode: types.BillingModePayPerRequest,
	})

	// If the table already exists that's fine — treat it as a no-op.
	var alreadyExists *types.ResourceInUseException
	if errors.As(err, &alreadyExists) {
		log.Printf("table %q already exists — skipping creation", tableName)
		return nil
	}

	return err
}

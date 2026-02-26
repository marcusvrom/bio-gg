package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/marcusvrom/bio-gg/internal/repository"
)

type healthResponse struct {
	Status   string `json:"status"`   // "ok" | "degraded"
	DynamoDB string `json:"dynamodb"` // "ok" | "unreachable"
	Time     string `json:"time"`
}

// Health returns an http.HandlerFunc that pings DynamoDB and reports
// the overall system status. Useful for Docker health checks and
// load-balancer probes.
func Health(db *repository.DynamoClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dynamoStatus := "ok"

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if _, err := db.Client().ListTables(ctx, &dynamodb.ListTablesInput{}); err != nil {
			dynamoStatus = "unreachable"
		}

		overallStatus := "ok"
		if dynamoStatus != "ok" {
			overallStatus = "degraded"
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(healthResponse{ //nolint:errcheck
			Status:   overallStatus,
			DynamoDB: dynamoStatus,
			Time:     time.Now().UTC().Format(time.RFC3339),
		})
	}
}

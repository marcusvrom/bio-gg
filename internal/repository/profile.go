package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/marcusvrom/bio-gg/internal/models"
)

// FullProfile aggregates every item stored under one user's partition key
// (PK = USER#<username>).  A single DynamoDB Query returns all of them.
type FullProfile struct {
	Profile  *models.UserProfile    `json:"profile"`
	Links    []models.UserLink      `json:"links"`
	Riot     *models.RiotIntegration `json:"riot,omitempty"`
	Comments []models.Comment       `json:"comments"`
}

// UpsertProfile creates or updates the UserProfile item using UpdateItem with
// if_not_exists on createdAt — so the creation timestamp is never overwritten
// on subsequent logins.
//
// Using UpdateItem instead of PutItem is the correct DynamoDB pattern for
// "upsert with field preservation": PutItem always replaces the entire item,
// which would zero out any fields we don't pass (e.g. bio set by the user).
func (dc *DynamoClient) UpsertProfile(ctx context.Context, p models.UserProfile) error {
	_, err := dc.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(dc.tableName),

		// Key identifies the item (both hash and range key are required).
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: p.PK},
			"SK": &types.AttributeValueMemberS{Value: p.SK},
		},

		// SET updates specific attributes.  if_not_exists(createdAt, :n)
		// sets createdAt to :n only on the first write; subsequent calls
		// leave it unchanged.  Expression attribute names (#x) protect us
		// from any future collision with DynamoDB reserved words.
		UpdateExpression: aws.String(
			"SET #u = :u, #d = :d, #a = :a, #upd = :n, " +
				"#crt = if_not_exists(#crt, :n)",
		),
		ExpressionAttributeNames: map[string]string{
			"#u":   "username",
			"#d":   "discordId",
			"#a":   "avatarUrl",
			"#upd": "updatedAt",
			"#crt": "createdAt",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":u": &types.AttributeValueMemberS{Value: p.Username},
			":d": &types.AttributeValueMemberS{Value: p.DiscordID},
			":a": &types.AttributeValueMemberS{Value: p.AvatarURL},
			":n": &types.AttributeValueMemberS{Value: p.UpdatedAt},
		},
	})
	if err != nil {
		return fmt.Errorf("upsert profile %s: %w", p.Username, err)
	}
	return nil
}

// UpsertLink creates or replaces a social link item (PK/SK come from the
// struct so the caller controls which provider is being set).
func (dc *DynamoClient) UpsertLink(ctx context.Context, l models.UserLink) error {
	item, err := attributevalue.MarshalMap(l)
	if err != nil {
		return fmt.Errorf("marshal link: %w", err)
	}
	_, err = dc.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(dc.tableName),
		Item:      item,
	})
	if err != nil {
		return fmt.Errorf("put link %s: %w", l.Provider, err)
	}
	return nil
}

// GetFullProfile fetches all items for a user in a single Query call and
// returns them sorted by SK (DynamoDB sorts range keys lexicographically, so
// COMMENT items arrive in chronological order because of the RFC3339 prefix).
//
// Returns nil, nil when no PROFILE item is found (user does not exist).
func (dc *DynamoClient) GetFullProfile(ctx context.Context, username string) (*FullProfile, error) {
	out, err := dc.client.Query(ctx, &dynamodb.QueryInput{
		TableName: aws.String(dc.tableName),

		// Fetch every item whose PK equals USER#<username>.
		KeyConditionExpression: aws.String("PK = :pk"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": &types.AttributeValueMemberS{Value: "USER#" + username},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("query user %s: %w", username, err)
	}

	var result FullProfile

	for _, raw := range out.Items {
		skAttr, ok := raw["SK"].(*types.AttributeValueMemberS)
		if !ok {
			continue
		}
		sk := skAttr.Value

		switch {
		case strings.HasPrefix(sk, "PROFILE#"):
			var p models.UserProfile
			if err := attributevalue.UnmarshalMap(raw, &p); err == nil {
				result.Profile = &p
			}

		// LINK#riot must be checked before the generic LINK# prefix because
		// RiotIntegration has different fields than UserLink.
		case sk == "LINK#riot":
			var riot models.RiotIntegration
			if err := attributevalue.UnmarshalMap(raw, &riot); err == nil {
				result.Riot = &riot
			}

		case strings.HasPrefix(sk, "LINK#"):
			var l models.UserLink
			if err := attributevalue.UnmarshalMap(raw, &l); err == nil {
				result.Links = append(result.Links, l)
			}

		case strings.HasPrefix(sk, "COMMENT#"):
			var c models.Comment
			if err := attributevalue.UnmarshalMap(raw, &c); err == nil {
				result.Comments = append(result.Comments, c)
			}
		}
	}

	if result.Profile == nil {
		return nil, nil // user does not exist
	}
	return &result, nil
}

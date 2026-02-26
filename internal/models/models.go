package models

// ─────────────────────────────────────────────────────────────
//  Single Table Design — Bio.gg
//
//  Access Patterns → Single Query per profile page:
//    PK = USER#<username>  →  returns profile + links + comments
//
//  Key Schema:
//    PK  (Hash)  | SK (Range)
//    ─────────────────────────────────────────────────
//    USER#alice  | PROFILE#alice        → UserProfile
//    USER#alice  | LINK#twitter         → UserLink
//    USER#alice  | LINK#twitch          → UserLink
//    USER#alice  | LINK#riot            → RiotIntegration
//    USER#alice  | COMMENT#<ts>#<id>    → Comment  (sortable by time)
// ─────────────────────────────────────────────────────────────

// UserProfile is stored at SK = PROFILE#<username>
type UserProfile struct {
	PK        string `dynamodbav:"PK"`        // USER#<username>
	SK        string `dynamodbav:"SK"`        // PROFILE#<username>
	Username  string `dynamodbav:"username"`
	Bio       string `dynamodbav:"bio"`
	AvatarURL string `dynamodbav:"avatarUrl"`
	DiscordID string `dynamodbav:"discordId"` // Discord snowflake ID
	CreatedAt string `dynamodbav:"createdAt"` // RFC3339
	UpdatedAt string `dynamodbav:"updatedAt"` // RFC3339
}

// UserLink is stored at SK = LINK#<provider>
// Provider is one of: twitter | twitch | youtube
type UserLink struct {
	PK          string `dynamodbav:"PK"`
	SK          string `dynamodbav:"SK"`
	Provider    string `dynamodbav:"provider"`
	DisplayName string `dynamodbav:"displayName"` // handle shown on the card
	URL         string `dynamodbav:"url"`
}

// RiotIntegration is stored at SK = LINK#riot
// Riot data is refreshed asynchronously by the background worker pool.
type RiotIntegration struct {
	PK           string  `dynamodbav:"PK"`
	SK           string  `dynamodbav:"SK"`
	RiotPUUID    string  `dynamodbav:"riotPuuid"`
	GameName     string  `dynamodbav:"gameName"`  // in-game name
	TagLine      string  `dynamodbav:"tagLine"`   // e.g. "BR1"
	ValorantRank string  `dynamodbav:"valorantRank"`
	ValorantElo  int     `dynamodbav:"valorantElo"`
	KDA          float64 `dynamodbav:"kda"`        // last 5 matches average
	LastUpdated  string  `dynamodbav:"lastUpdated"` // RFC3339
}

// Comment is stored at SK = COMMENT#<RFC3339-timestamp>#<ulid>
// Using timestamp prefix makes comments naturally sortable by time.
type Comment struct {
	PK          string `dynamodbav:"PK"`
	SK          string `dynamodbav:"SK"`
	AuthorID    string `dynamodbav:"authorId"`   // Discord ID of the commenter
	AuthorName  string `dynamodbav:"authorName"`
	AuthorAvatar string `dynamodbav:"authorAvatar"`
	Content     string `dynamodbav:"content"`
	CreatedAt   string `dynamodbav:"createdAt"` // RFC3339
}

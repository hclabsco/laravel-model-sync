package models

import (
	"net/netip"
	"time"
	"uuid"

	guuid "github.com/google/uuid"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
)

// User is the skeleton's model, copied from a new Laravel Go application.
type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type Status string

// Timestamps is embedded, so its fields are Post's columns; it has no ID, so it
// is not a model of its own.
type Timestamps struct {
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Post struct {
	ID          int64
	UserID      int64
	Title       string
	Body        *string
	GitHubLogin string
	Token       string `db:"gh_token"`
	Status      Status `db:",default"`
	Ignored     string `db:"-"`
	User        *User     `model:"belongs_to"`
	Comments    []Comment `model:"has_many"`
	Timestamps
}

type Comment struct {
	ID     int64
	PostID int64
	Body   string
}

type Prefs struct {
	Theme string
}

type Money struct {
	Amount   int64
	Currency string
}

// Decimal is a value type the check cannot map.
type Decimal struct {
	value string
}

type Person struct {
	ID     guuid.UUID
	Prefs  db.JSON[Prefs]
	Secret crypt.Encrypted[string]
	Total  Money `db:",embed"`
	Price  Decimal
}

func (Person) TableName() string { return "people_v2" }

type Rank int

type Category struct {
	ID       int64
	ParentID *int64
	Data     []byte
	Ratio    float64
	Active   bool
	Rank     Rank
}

// Invoice is the example in Laravel Go's models.md, "Defining fields".
type Invoice struct {
	ID         uuid.UUID       `json:"id"`
	Number     string          `json:"number"`
	Subtotal   numeric.Decimal `json:"subtotal"`
	Paid       bool            `json:"paid" db:",default"`
	DueOn      *date.Date      `json:"due_on"`
	BilledFrom *netip.Addr     `json:"billed_from"`
	Embedding  db.Vector       `json:"embedding"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type Role struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Membership struct {
	Level string `json:"level" db:",default"`
}

// UserRole is the join-row type in Laravel Go's model-relationships.md: it
// reads Role through the pivot table, so it is not a model of its own.
type UserRole struct {
	Role
	Join Membership `json:"join" model:"join"`
}

// SearchEmbeddingDimensions makes Comment searchable by meaning (search.md).
func (Comment) SearchEmbeddingDimensions() int { return 1536 }

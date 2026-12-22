package image

import (
	"server/internal/user"

	"gorm.io/gorm"
)

// Query represents an image search query
type Query struct {
	Prefix   string
	Semantic bool
	Tags     []string
	User     *user.User
	Cursor   int
	Limit    int
}

// QueryBuilder builds image queries
type QueryBuilder struct {
	query Query
}

func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{
		query: Query{
			Cursor: 0,
			Limit:  0,
		},
	}
}

func (b *QueryBuilder) Prefix(prefix string) *QueryBuilder {
	b.query.Prefix = prefix
	return b
}

// Semantic makes Prefix a natural-language CLIP query rather than a filename
// prefix. It is opt-in to preserve the existing filename-search API.
func (b *QueryBuilder) Semantic(semantic bool) *QueryBuilder {
	b.query.Semantic = semantic
	return b
}

func (b *QueryBuilder) Tags(tags []string) *QueryBuilder {
	b.query.Tags = tags
	return b
}

func (b *QueryBuilder) User(user *user.User) *QueryBuilder {
	b.query.User = user
	return b
}

func (b *QueryBuilder) Cursor(cursor int) *QueryBuilder {
	b.query.Cursor = cursor
	return b
}

func (b *QueryBuilder) Limit(limit int) *QueryBuilder {
	b.query.Limit = limit
	return b
}

func (b *QueryBuilder) Build() *Query {
	return &b.query
}

// HasFilter reports whether the query narrows the result set at all. Cursor and
// limit only page through results, so they do not count.
func (q *Query) HasFilter() bool {
	return q.Prefix != "" || len(q.Tags) > 0 || q.User != nil
}

func ApplyCursorLimit(db *gorm.DB, cursor, limit int) *gorm.DB {
	if limit != 0 {
		db = db.Limit(limit)
	}

	if cursor != 0 {
		db = db.Offset(cursor)
	}

	return db
}

package image

import (
	"server/internal/user"
	"strings"

	"gorm.io/gorm"
)

// Query represents an image search query
type Query struct {
	// Prefix matches the start of the filename.
	Prefix string
	// Text is a natural-language query ranked by similarity.
	Text string
	Tags []string
	User *user.User
	// IDs restricts the result to these images. Nil means no restriction.
	IDs    []uint
	Cursor int
	Limit  int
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

// Text ranks results by similarity to a natural-language query. It combines
// with every other filter.
func (b *QueryBuilder) Text(text string) *QueryBuilder {
	b.query.Text = text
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
// limit only page through results, so they do not count. Text does not count
// either: it ranks images rather than selecting them.
func (q *Query) HasFilter() bool {
	return q.Prefix != "" || len(q.Tags) > 0 || q.User != nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// WherePrefix matches values of column starting with prefix, taking LIKE
// wildcards in prefix literally.
func WherePrefix(db *gorm.DB, column, prefix string) *gorm.DB {
	return db.Where(column+` LIKE ? ESCAPE '\'`, likeEscaper.Replace(prefix)+"%")
}

// PageRanked returns one page of the ranked IDs that are also in matching,
// keeping the ranking order.
func PageRanked(ranked, matching []uint, cursor, limit int) []uint {
	allowed := make(map[uint]struct{}, len(matching))
	for _, id := range matching {
		allowed[id] = struct{}{}
	}
	page := make([]uint, 0, limit)
	for _, id := range ranked {
		if _, ok := allowed[id]; !ok {
			continue
		}
		if cursor > 0 {
			cursor--
			continue
		}
		if len(page) == limit {
			break
		}
		page = append(page, id)
	}
	return page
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

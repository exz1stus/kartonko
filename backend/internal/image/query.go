package image

import (
	"server/internal/user"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// Query represents an image search query
type Query struct {
	// Prefix matches the start of the filename.
	Prefix string
	// Text ranks images by name, tags and similarity to a description.
	Text string
	// Semantic ranks images only by similarity to a description.
	Semantic string
	// Similar ranks images by similarity to the image with this vector.
	Similar []float32
	Tags    []string
	User    *user.User
	// Library restricts the result to the images of this user, if set. Unlike
	// User it is not a filter that somebody chose.
	Library uint
	// FoundBy restricts the result to what this user can find, if set. It comes on
	// top of what the viewer can find.
	FoundBy uint
	// Filters are conditions that all have to match, see ParseFilters.
	Filters []Filter
	// matches holds the images that clearly match a term such as semantic:dog, by
	// the term. It is set by Ranker.Resolve.
	matches map[Term][]uint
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

// Text ranks results by how well their name, tags and content match. It
// combines with every other filter.
func (b *QueryBuilder) Text(text string) *QueryBuilder {
	b.query.Text = text
	return b
}

// Semantic ranks results only by similarity to a description.
func (b *QueryBuilder) Semantic(description string) *QueryBuilder {
	b.query.Semantic = description
	return b
}

// Similar ranks results by similarity to the image with this vector.
func (b *QueryBuilder) Similar(vector []float32) *QueryBuilder {
	b.query.Similar = vector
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

func (b *QueryBuilder) Library(userID uint) *QueryBuilder {
	b.query.Library = userID
	return b
}

func (b *QueryBuilder) Filters(filters []Filter) *QueryBuilder {
	b.query.Filters = filters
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

// IsRanked reports whether results are ordered by relevance.
func (q *Query) IsRanked() bool {
	return q.Text != "" || q.Semantic != "" || len(q.Similar) > 0 || q.describes()
}

func (q *Query) describes() bool {
	return slices.ContainsFunc(q.Filters, Filter.describes)
}

// HasFilter reports whether the query narrows the result set at all. Cursor and
// limit only page through results, so they do not count. Text and Semantic do
// not count either: they rank images rather than selecting them.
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

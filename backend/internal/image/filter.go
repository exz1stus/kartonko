package image

import (
	"context"
	"fmt"
	"server/internal/access"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

const (
	filterPrefix     = "prefix"
	filterTag        = "tag"
	filterUser       = "user"
	filterBoard      = "board"
	filterFormat     = "format"
	filterResolution = "resolution"
	filterSemantic   = "semantic"
	filterSource     = "source"
	filterVisibility = "visibility"
	// filterText matches like the text of a query. It cannot be typed.
	filterText = "text"
)

// typedKeys are the keys that ParseFilters knows.
var typedKeys = []string{
	filterPrefix, filterTag, filterUser, filterBoard, filterFormat, filterResolution, filterSemantic, filterSource, filterVisibility,
}

type filterOp int

const (
	filterTerm filterOp = iota
	filterNot
	filterAll
	filterAny
)

// Filter is a condition on images. It is either one `key:value` term or a
// combination of other filters.
type Filter struct {
	op    filterOp
	key   string
	value string
	args  []Filter
	// decides makes a filter that describes images select those that clearly
	// match, instead of ranking all of them.
	decides bool
}

// Term is a key and the value that images are compared with.
type Term struct {
	Key, Value string
}

// negated moves a negation down to the terms, so that evaluation only meets
// negated terms.
func (f Filter) negated() Filter {
	switch f.op {
	case filterNot:
		return f.args[0].normalized()
	case filterAll, filterAny:
		result := Filter{op: filterAny}
		if f.op == filterAny {
			result.op = filterAll
		}
		for _, arg := range f.args {
			result.args = append(result.args, arg.negated())
		}
		return result
	default:
		return Filter{op: filterNot, args: []Filter{f}}
	}
}

func (f Filter) normalized() Filter {
	switch f.op {
	case filterNot:
		return f.args[0].negated()
	case filterAll, filterAny:
		result := Filter{op: f.op}
		for _, arg := range f.args {
			result.args = append(result.args, arg.normalized())
		}
		return result
	default:
		return f
	}
}

// terms calls visit for every term.
func (f Filter) terms(visit func(key, value string)) {
	if f.op == filterTerm {
		visit(f.key, f.value)
	}
	for _, arg := range f.args {
		arg.terms(visit)
	}
}

// describes reports whether the filter only tells what images should show. Such
// a filter ranks images instead of deciding which ones clearly match.
func (f Filter) describes() bool {
	if f.decides {
		return false
	}
	onlySemantic := true
	f.terms(func(key, _ string) { onlySemantic = onlySemantic && key == filterSemantic })
	return onlySemantic && f.normalized().hasDescription()
}

func (f Filter) hasDescription() bool {
	switch f.op {
	case filterTerm:
		return true
	case filterAll:
		return slices.ContainsFunc(f.args, Filter.hasDescription)
	case filterAny:
		return !slices.ContainsFunc(f.args, func(arg Filter) bool { return !arg.hasDescription() })
	default:
		return false
	}
}

// WhereFilters applies the filters of a query to a statement that selects from
// image_metadata. Filters that rank images are up to Ranker.
func WhereFilters(db *gorm.DB, query *Query) *gorm.DB {
	for _, filter := range query.Filters {
		if filter.describes() {
			continue
		}
		var args []any
		condition := filter.condition(db.Statement.Context, query.matches, &args)
		db = db.Where(condition, args...)
	}
	return db
}

func (f Filter) condition(ctx context.Context, matches map[Term][]uint, args *[]any) string {
	switch f.op {
	case filterNot:
		return "(NOT " + f.args[0].condition(ctx, matches, args) + ")"
	case filterAll, filterAny:
		conditions := make([]string, 0, len(f.args))
		for _, arg := range f.args {
			conditions = append(conditions, arg.condition(ctx, matches, args))
		}
		if f.op == filterAll {
			return "(" + strings.Join(conditions, " AND ") + ")"
		}
		return "(" + strings.Join(conditions, " OR ") + ")"
	}

	switch f.key {
	case filterPrefix:
		*args = append(*args, likeEscaper.Replace(f.value)+"%")
		return `(image_metadata.filename LIKE ? ESCAPE '\')`
	case filterTag:
		*args = append(*args, f.value)
		return `EXISTS (SELECT 1 FROM image_tags JOIN tags ON tags.id = image_tags.tag_id AND tags.deleted_at IS NULL
			WHERE image_tags.image_metadata_id = image_metadata.id AND tags.name = ?)`
	case filterBoard:
		listed, listedArgs := access.Listed(ctx, "boards")
		*args = append(append(*args, f.value), listedArgs...)
		return `EXISTS (SELECT 1 FROM board_items JOIN boards ON boards.id = board_items.board_id AND boards.deleted_at IS NULL
			WHERE board_items.image_id = image_metadata.id AND boards.slug = ? AND ` + listed + `)`
	case filterVisibility:
		*args = append(*args, strings.ToLower(f.value))
		return `(image_metadata.visibility = ?)`
	case filterSource:
		// Where an image came from is only shown to others if it is public.
		value := strings.ToLower(f.value)
		*args = append(*args, access.From(ctx).UserID, value, likeEscaper.Replace(value)+`\_%`, "%"+likeEscaper.Replace(value)+"%", "%"+likeEscaper.Replace(value)+"%")
		return `EXISTS (SELECT 1 FROM discover_items WHERE discover_items.image_id = image_metadata.id
			AND (discover_items.user_id = ? OR discover_items.public)
			AND (discover_items.provider = ? OR discover_items.provider LIKE ? ESCAPE '\'
				OR LOWER(discover_items.title) LIKE ? ESCAPE '\' OR LOWER(discover_items.url) LIKE ? ESCAPE '\'))`
	case filterFormat:
		*args = append(*args, normalizeFormat(f.value))
		return `(image_metadata.format = ?)`
	case filterResolution:
		condition, values, err := resolutionCondition(f.value)
		if err != nil {
			return "(1 = 0)" // ParseFilters does not let it through.
		}
		*args = append(*args, values...)
		return condition
	case filterUser:
		*args = append(*args, f.value)
		return `(image_metadata.user_id IN (SELECT id FROM users WHERE username = ? AND deleted_at IS NULL))`
	default:
		// The IDs are part of the statement, because there can be more of them
		// than a statement can have parameters.
		ids := matches[Term{f.key, f.value}]
		if len(ids) == 0 {
			return "(1 = 0)"
		}
		list := make([]string, 0, len(ids))
		for _, id := range ids {
			list = append(list, strconv.FormatUint(uint64(id), 10))
		}
		return "(image_metadata.id IN (" + strings.Join(list, ",") + "))"
	}
}

// ExactFilters returns the filters for the other parameters of a query, leaving
// out empty ones.
func ExactFilters(prefix, text, semantic, username string, tags []string) []Filter {
	var filters []Filter
	add := func(key, value string) {
		if value = strings.TrimSpace(value); value != "" {
			filters = append(filters, Filter{key: key, value: value})
		}
	}
	add(filterPrefix, prefix)
	add(filterText, text)
	add(filterSemantic, semantic)
	add(filterUser, username)
	for _, tag := range tags {
		add(filterTag, tag)
	}
	return filters
}

// Deciding returns filters that select images, also by what they show, so that
// the result has an end and can be sorted by date.
func Deciding(filters []Filter) []Filter {
	deciding := make([]Filter, len(filters))
	for i, filter := range filters {
		filter.decides = true
		deciding[i] = filter
	}
	return deciding
}

const (
	maxFilterTerms   = 30
	maxSemanticTerms = 8
	maxFilterDepth   = 20
)

// ParseFilters reads a filter expression and returns the filters that all have
// to match.
//
//	!user:alice                    not uploaded by alice
//	tag:cat|dog&funny              cat, or both dog and funny
//	(tag:cat | user:bob) prefix:a  a space means "and"
//
// A key applies to all values up to the next key, so `!tag:cat|dog` leaves out
// both. `&` binds tighter than `|`, and both tighter than a space. A comma means
// `&` between tags. Values with spaces or operators are quoted.
func ParseFilters(input string) ([]Filter, error) {
	parser := filterParser{input: input}
	filters, err := parser.sequence()
	if err != nil {
		return nil, err
	}
	if parser.pos < len(input) {
		return nil, fmt.Errorf("unexpected %q in filter", input[parser.pos:])
	}
	return filters, nil
}

type filterParser struct {
	input         string
	pos           int
	depth         int
	terms         int
	semanticTerms int
}

func (p *filterParser) skipSpaces() {
	for p.pos < len(p.input) && p.input[p.pos] == ' ' {
		p.pos++
	}
}

// accept skips one of the characters, along with spaces around it.
func (p *filterParser) accept(characters string) bool {
	start := p.pos
	p.skipSpaces()
	if p.pos < len(p.input) && strings.IndexByte(characters, p.input[p.pos]) >= 0 {
		p.pos++
		p.skipSpaces()
		return true
	}
	p.pos = start
	return false
}

func (p *filterParser) nested(parse func() (Filter, error)) (Filter, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxFilterDepth {
		return Filter{}, fmt.Errorf("filter is nested too deeply")
	}
	return parse()
}

// sequence reads filters separated by spaces, up to a closing parenthesis.
func (p *filterParser) sequence() ([]Filter, error) {
	var filters []Filter
	for {
		p.skipSpaces()
		if p.pos == len(p.input) || p.input[p.pos] == ')' {
			return filters, nil
		}
		filter, err := p.combination("&", p.filter, p.atKey)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
}

// combination reads operands joined by `|` and and-operators for as long as
// more reports that another operand of this kind follows the operator.
func (p *filterParser) combination(and string, operand func() (Filter, error), more func() bool) (Filter, error) {
	either := Filter{op: filterAny}
	both := Filter{op: filterAll}
	for {
		next, err := p.nested(operand)
		if err != nil {
			return Filter{}, err
		}
		both.args = append(both.args, next)
		start := p.pos
		if p.accept(and) && more() {
			continue
		}
		p.pos = start
		either.args = append(either.args, both.simplified())
		both.args = nil
		if p.accept("|") && more() {
			continue
		}
		p.pos = start
		return either.simplified(), nil
	}
}

func (f Filter) simplified() Filter {
	if len(f.args) == 1 {
		return f.args[0]
	}
	return f
}

// key returns the key at the current position and its length with the colon.
func (p *filterParser) key(from int) (string, int) {
	for _, key := range typedKeys {
		end := from + len(key)
		if end < len(p.input) && p.input[end] == ':' && strings.EqualFold(p.input[from:end], key) {
			return key, len(key) + 1
		}
	}
	return "", 0
}

// atKey reports whether a key follows, perhaps after `!` and `(`. At the end of
// the input it is true as well, to report the missing operand.
func (p *filterParser) atKey() bool {
	pos := p.pos
	for pos < len(p.input) && strings.IndexByte("!( ", p.input[pos]) >= 0 {
		pos++
	}
	key, _ := p.key(pos)
	return key != "" || pos == len(p.input)
}

func (p *filterParser) filter() (Filter, error) {
	if p.accept("!") {
		filter, err := p.nested(p.filter)
		return Filter{op: filterNot, args: []Filter{filter}}, err
	}
	if p.accept("(") {
		filters, err := p.sequence()
		if err != nil {
			return Filter{}, err
		}
		if len(filters) == 0 || !p.closed() {
			return Filter{}, fmt.Errorf("unbalanced parentheses in filter")
		}
		return Filter{op: filterAll, args: filters}.simplified(), nil
	}
	key, length := p.key(p.pos)
	if key == "" {
		return Filter{}, fmt.Errorf("unknown filter %q", p.input[p.pos:])
	}
	p.pos += length
	return p.values(key)
}

func (p *filterParser) closed() bool {
	p.skipSpaces()
	if p.pos < len(p.input) && p.input[p.pos] == ')' {
		p.pos++
		return true
	}
	return false
}

func (p *filterParser) values(key string) (Filter, error) {
	and := "&"
	if key == filterTag {
		and = "&,"
	}
	return p.combination(and, func() (Filter, error) { return p.value(key) }, func() bool { return p.pos == len(p.input) || !p.atKey() })
}

func (p *filterParser) value(key string) (Filter, error) {
	if p.accept("!") {
		filter, err := p.nested(func() (Filter, error) { return p.value(key) })
		return Filter{op: filterNot, args: []Filter{filter}}, err
	}
	if p.accept("(") {
		filter, err := p.values(key)
		if err == nil && !p.closed() {
			err = fmt.Errorf("unbalanced parentheses in filter")
		}
		return filter, err
	}

	var value string
	rest := p.input[p.pos:]
	if quoted, ok := strings.CutPrefix(rest, `"`); ok {
		end := strings.IndexByte(quoted, '"')
		if end < 0 {
			return Filter{}, fmt.Errorf("missing closing quote in filter")
		}
		value = quoted[:end]
		p.pos += end + 2
	} else {
		stop := ` |&()"`
		if key == filterTag {
			stop += ","
		}
		end := strings.IndexAny(rest, stop)
		if end < 0 {
			end = len(rest)
		}
		value = rest[:end]
		p.pos += end
	}
	if value = strings.TrimSpace(value); value == "" {
		return Filter{}, fmt.Errorf("missing value of %s:", key)
	}

	if key == filterResolution {
		if _, _, err := resolutionCondition(value); err != nil {
			return Filter{}, err
		}
	}

	if key == filterVisibility {
		if _, err := access.Parse(strings.ToLower(value)); err != nil {
			return Filter{}, err
		}
	}

	p.terms++
	if key == filterSemantic {
		p.semanticTerms++
	}
	if p.terms > maxFilterTerms || p.semanticTerms > maxSemanticTerms {
		return Filter{}, fmt.Errorf("too many values in filter")
	}
	return Filter{key: key, value: value}, nil
}

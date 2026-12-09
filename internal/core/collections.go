package core

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Role is a member's permission level in a collection.
type Role string

// Roles, from least to most privileged.
const (
	RoleViewer Role = "viewer"
	RoleEditor Role = "editor"
	RoleOwner  Role = "owner"
)

func (r Role) rank() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleEditor:
		return 2
	case RoleOwner:
		return 3
	}
	return 0
}

// Collection is a group of memories shared by its members. Role is the
// requesting actor's role when the collection was loaded for an actor.
type Collection struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsPersonal  bool      `json:"is_personal"`
	Timezone    string    `json:"timezone"`
	Currency    string    `json:"currency"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Role        Role      `json:"role,omitempty"`
}

// Location returns the collection's timezone (UTC if the stored name is unknown).
func (c *Collection) Location() *time.Location {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

const collectionCols = `c.id, c.slug, c.name, c.description, c.is_personal, c.timezone, c.currency,
	coalesce(c.created_by::text, ''), c.created_at, c.updated_at, m.role`

func scanCollection(row pgx.Row) (*Collection, error) {
	c := &Collection{}
	err := row.Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.IsPersonal, &c.Timezone, &c.Currency,
		&c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.Role)
	return c, err
}

var currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c", "ß", "ss")

func slugify(s string) string {
	s = accentReplacer.Replace(strings.ToLower(s))
	var b strings.Builder
	dash := true // suppresses leading dashes
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	if out == "" {
		out = "collection"
	}
	return out
}

type collectionParams struct {
	Name, SlugBase, Description string
	Personal                    bool
	Timezone, Currency          string
}

// createCollectionTx inserts a collection with a unique slug, the creator as
// owner, and the default seeds. Callers have validated the params.
func (s *Service) createCollectionTx(ctx context.Context, tx pgx.Tx, userID string, p collectionParams) (*Collection, error) {
	base := slugify(p.SlugBase)
	if p.SlugBase == "" {
		base = slugify(p.Name)
	}
	var id string
	for i := 1; ; i++ {
		slug := base
		if i > 1 {
			slug = base + "-" + strconv.Itoa(i)
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO collections (slug, name, description, is_personal, timezone, currency, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (slug) DO NOTHING RETURNING id`,
			slug, p.Name, p.Description, p.Personal, p.Timezone, p.Currency, userID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			if i > 1000 {
				return nil, NewError(Conflict, "could not find a free URL slug for %q", p.Name)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	if _, err := tx.Exec(ctx, `INSERT INTO collection_members (collection_id, user_id, role) VALUES ($1, $2, 'owner')`, id, userID); err != nil {
		return nil, err
	}
	if err := seedCollection(ctx, tx, id, userID); err != nil {
		return nil, err
	}
	return scanCollection(tx.QueryRow(ctx, `
		SELECT `+collectionCols+` FROM collections c JOIN collection_members m ON m.collection_id = c.id AND m.user_id = $2
		WHERE c.id = $1`, id, userID))
}

func validateCollectionFields(name, description, tz, currency string) (map[string]string, string) {
	fields := map[string]string{}
	name = strings.TrimSpace(name)
	if name == "" {
		fields["name"] = "is required"
	} else if utf8.RuneCountInString(name) > maxNameLen {
		fields["name"] = "must be at most 100 characters"
	}
	if utf8.RuneCountInString(description) > 1000 {
		fields["description"] = "must be at most 1000 characters"
	}
	if _, err := time.LoadLocation(tz); err != nil || tz == "" || tz == "Local" {
		fields["timezone"] = "must be an IANA timezone name such as Europe/Madrid or America/New_York"
	}
	if !currencyRE.MatchString(currency) {
		fields["currency"] = "must be a 3-letter ISO 4217 currency code such as USD or EUR"
	}
	return fields, name
}

// CreateCollectionInput is the data for a new shared collection. Empty
// Timezone/Currency fall back to the service defaults.
type CreateCollectionInput struct {
	Name        string
	Description string
	Timezone    string
	Currency    string
}

// CreateCollection creates a shared collection owned by the actor, seeded with
// the default entry types and the Overview dashboard.
func (s *Service) CreateCollection(ctx context.Context, actor Actor, in CreateCollectionInput) (*Collection, error) {
	if err := actor.requireWrite(); err != nil {
		return nil, err
	}
	if in.Timezone == "" {
		in.Timezone = s.cfg.DefaultTimezone
	}
	if in.Currency == "" {
		in.Currency = s.cfg.DefaultCurrency
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	fields, name := validateCollectionFields(in.Name, in.Description, in.Timezone, in.Currency)
	if len(fields) > 0 {
		return nil, NewValidation("invalid input", fields)
	}
	var c *Collection
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		c, err = s.createCollectionTx(ctx, tx, actor.UserID, collectionParams{
			Name: name, Description: strings.TrimSpace(in.Description), Timezone: in.Timezone, Currency: in.Currency,
		})
		return err
	})
	return c, err
}

// ListCollections returns every collection the actor belongs to, personal first.
func (s *Service) ListCollections(ctx context.Context, actor Actor) ([]Collection, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+collectionCols+` FROM collections c
		JOIN collection_members m ON m.collection_id = c.id AND m.user_id = $1
		ORDER BY c.is_personal DESC, lower(c.name), c.id`, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// GetCollection finds a collection the actor belongs to by id, slug or
// case-insensitive exact name. Anything else is NotFound.
func (s *Service) GetCollection(ctx context.Context, actor Actor, ref string) (*Collection, error) {
	ref = strings.TrimSpace(ref)
	all, err := s.ListCollections(ctx, actor)
	if err != nil {
		return nil, err
	}
	notFound := func() error {
		keys := make([]string, 0, len(all))
		for _, c := range all {
			keys = append(keys, c.Slug)
		}
		return NewError(NotFound, "collection %q not found; your collections are: %s", ref, strings.Join(keys, ", "))
	}
	if ref == "" {
		return nil, notFound()
	}
	if ValidUUID(ref) {
		for i := range all {
			if all[i].ID == strings.ToLower(ref) {
				return &all[i], nil
			}
		}
	}
	for i := range all {
		if strings.EqualFold(all[i].Slug, ref) {
			return &all[i], nil
		}
	}
	var match []int
	for i := range all {
		if strings.EqualFold(all[i].Name, ref) {
			match = append(match, i)
		}
	}
	switch len(match) {
	case 0:
		return nil, notFound()
	case 1:
		return &all[match[0]], nil
	}
	slugs := make([]string, len(match))
	for i, m := range match {
		slugs[i] = all[m].Slug
	}
	return nil, NewValidation("several collections are named "+strconv.Quote(ref)+"; use one of these slugs: "+strings.Join(slugs, ", "), map[string]string{"collection": "ambiguous name"})
}

// ResolveCollection implements default collection resolution: an explicit ref
// is looked up with GetCollection; an empty ref uses the token's default
// collection if it is still accessible, otherwise the actor's personal one.
func (s *Service) ResolveCollection(ctx context.Context, actor Actor, ref string) (*Collection, error) {
	if strings.TrimSpace(ref) != "" {
		return s.GetCollection(ctx, actor, ref)
	}
	if actor.TokenID != "" {
		var def *string
		if err := s.pool.QueryRow(ctx, `SELECT default_collection_id::text FROM api_tokens WHERE id = $1`, actor.TokenID).Scan(&def); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if def != nil {
			if c, err := scanCollection(s.pool.QueryRow(ctx, `
				SELECT `+collectionCols+` FROM collections c
				JOIN collection_members m ON m.collection_id = c.id AND m.user_id = $2 WHERE c.id = $1`, *def, actor.UserID)); err == nil {
				return c, nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
	}
	c, err := scanCollection(s.pool.QueryRow(ctx, `
		SELECT `+collectionCols+` FROM collections c
		JOIN collection_members m ON m.collection_id = c.id AND m.user_id = $1 WHERE c.is_personal`, actor.UserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NewError(NotFound, "no personal collection found for this user")
	}
	return c, err
}

// Authorize loads the collection and verifies the actor holds at least the
// given role. Roles above viewer need a write-scope actor, checked first.
// Non-members (and malformed ids) get NotFound; insufficient roles Forbidden.
func (s *Service) Authorize(ctx context.Context, actor Actor, collectionID string, min Role) (*Collection, error) {
	return s.authorize(ctx, s.pool, actor, collectionID, min, false)
}

func (s *Service) authorize(ctx context.Context, q querier, actor Actor, collectionID string, min Role, lock bool) (*Collection, error) {
	if min.rank() > RoleViewer.rank() {
		if err := actor.requireWrite(); err != nil {
			return nil, err
		}
	}
	if !ValidUUID(collectionID) {
		return nil, NewError(NotFound, "collection not found")
	}
	sql := `SELECT ` + collectionCols + ` FROM collections c
		JOIN collection_members m ON m.collection_id = c.id AND m.user_id = $2 WHERE c.id = $1`
	if lock {
		sql += ` FOR UPDATE OF c`
	}
	c, err := scanCollection(q.QueryRow(ctx, sql, collectionID, actor.UserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NewError(NotFound, "collection not found")
	}
	if err != nil {
		return nil, err
	}
	if c.Role.rank() < min.rank() {
		return nil, NewError(Forbidden, "you are a %s of %q; this needs the %s role", c.Role, c.Name, min)
	}
	return c, nil
}

// UpdateCollectionInput holds optional changes; nil fields are left alone.
type UpdateCollectionInput struct {
	Name        *string
	Description *string
	Timezone    *string
	Currency    *string
}

// UpdateCollection changes settings of a collection (owners only).
func (s *Service) UpdateCollection(ctx context.Context, actor Actor, collectionID string, in UpdateCollectionInput) (*Collection, error) {
	c, err := s.Authorize(ctx, actor, collectionID, RoleOwner)
	if err != nil {
		return nil, err
	}
	name, desc, tz, cur := c.Name, c.Description, c.Timezone, c.Currency
	if in.Name != nil {
		name = *in.Name
	}
	if in.Description != nil {
		desc = *in.Description
	}
	if in.Timezone != nil {
		tz = strings.TrimSpace(*in.Timezone)
	}
	if in.Currency != nil {
		cur = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	fields, name := validateCollectionFields(name, desc, tz, cur)
	if len(fields) > 0 {
		return nil, NewValidation("invalid input", fields)
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE collections SET name = $2, description = $3, timezone = $4, currency = $5, updated_at = now() WHERE id = $1`,
			c.ID, name, strings.TrimSpace(desc), tz, cur); err != nil {
			return err
		}
		if tz == c.Timezone {
			return nil
		}
		// A date-only field means midnight in the collection timezone, so the
		// primary date of entries driven by one moves with the timezone.
		// (Datetime fields are absolute instants and stay put.) Only entries
		// whose stored date still matches the old zone are touched.
		types, err := loadTypes(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		for _, t := range types {
			if f, ok := t.field(t.DateField); !ok || f.Kind != KindDate {
				continue
			}
			if _, err := tx.Exec(ctx, `
				UPDATE entries SET at = ((data ->> $2)::date)::timestamp AT TIME ZONE $4
				WHERE type_id = $1 AND (data ->> $2) ~ '^\d{4}-\d{2}-\d{2}$'
				  AND at = ((data ->> $2)::date)::timestamp AT TIME ZONE $3`,
				t.ID, t.DateField, c.Timezone, tz); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Authorize(ctx, actor, c.ID, RoleViewer)
}

// DeleteCollection permanently removes a shared collection and everything in
// it. confirmName must equal the collection's name. Personal collections
// cannot be deleted.
func (s *Service) DeleteCollection(ctx context.Context, actor Actor, collectionID, confirmName string) error {
	c, err := s.Authorize(ctx, actor, collectionID, RoleOwner)
	if err != nil {
		return err
	}
	if c.IsPersonal {
		return NewError(Forbidden, "your personal collection cannot be deleted")
	}
	if strings.TrimSpace(confirmName) != c.Name {
		return NewValidation("type the collection name exactly to confirm deletion", map[string]string{"confirm": "does not match " + strconv.Quote(c.Name)})
	}
	if _, err = s.pool.Exec(ctx, `DELETE FROM collections WHERE id = $1`, c.ID); err != nil {
		return err
	}
	s.nudgePurge()
	return nil
}

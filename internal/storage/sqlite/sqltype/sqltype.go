package sqltype

import (
	"database/sql/driver"
	"fmt"
	"time"
	"uuid"
)

// UUID is a uuid.UUID kept in a TEXT column.
type UUID uuid.UUID

// Scan reads the text form.
func (u *UUID) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("scan uuid: unexpected type %T", src)
	}

	id, err := uuid.Parse(text)
	if err != nil {
		return fmt.Errorf("parse uuid: %w", err)
	}

	*u = UUID(id)

	return nil
}

// Value writes the text form.
func (u UUID) Value() (driver.Value, error) {
	return uuid.UUID(u).String(), nil
}

// Time is a time.Time kept in an INTEGER column as Unix milliseconds.
type Time time.Time

// Scan reads Unix milliseconds.
func (t *Time) Scan(src any) error {
	ms, ok := src.(int64)
	if !ok {
		return fmt.Errorf("scan time: unexpected type %T", src)
	}

	*t = Time(time.UnixMilli(ms).UTC())

	return nil
}

// Value writes Unix milliseconds.
func (t Time) Value() (driver.Value, error) {
	return time.Time(t).UnixMilli(), nil
}

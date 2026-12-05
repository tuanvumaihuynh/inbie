package sqltype

import (
	"database/sql/driver"
	"fmt"
	"time"
)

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

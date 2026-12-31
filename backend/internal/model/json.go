package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// JSON stores valid JSON as text on both MySQL and the local SQLite database.
type JSON json.RawMessage

func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	if !json.Valid(j) {
		return nil, fmt.Errorf("invalid JSON")
	}
	return string(j), nil
}
func (j *JSON) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = append((*j)[:0], v...)
	case int64, float64, bool:
		encoded, err := json.Marshal(v)
		if err != nil {
			return err
		}
		*j = encoded
	default:
		return fmt.Errorf("unsupported JSON type %T", value)
	}
	return nil
}
func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}
func (j *JSON) UnmarshalJSON(b []byte) error {
	if !json.Valid(b) {
		return fmt.Errorf("invalid JSON")
	}
	*j = append((*j)[:0], b...)
	return nil
}
func Encode(v any) JSON {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

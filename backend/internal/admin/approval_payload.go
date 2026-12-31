package admin

import (
	"bytes"
	"encoding/json"

	"ozon-erp/backend/internal/model"
	"ozon-erp/backend/pkg/cryptox"
)

// MySQL JSON may rewrite whitespace and object key order. Sign the decoded
// value instead of its transport representation, preserving exact numbers.
func canonicalApprovalPayload(payload model.JSON) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func approvalPayloadHash(payload model.JSON) (string, error) {
	canonical, err := canonicalApprovalPayload(payload)
	if err != nil {
		return "", err
	}
	return cryptox.Hash("approval:v2:" + string(canonical)), nil
}

func validApprovalPayload(payload model.JSON, digest string) bool {
	current, err := approvalPayloadHash(payload)
	if err != nil {
		return false
	}
	if digest == current {
		return true
	}
	// Verify existing requests without re-signing or accepting modified values.
	if cryptox.Hash(string(payload)) == digest {
		return true
	}
	var compact bytes.Buffer
	if json.Compact(&compact, payload) == nil && cryptox.Hash(compact.String()) == digest {
		return true
	}
	canonical, _ := canonicalApprovalPayload(payload)
	if cryptox.Hash(string(canonical)) == digest {
		return true
	}
	// Previous web client inserted user_id before operation-specific fields.
	// Rebuild that documented order after MySQL reordered the object keys.
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return false
	}
	order := []string{"user_id", "amount", "reason", "nickname", "email", "plan_code", "device_id"}
	var rebuilt bytes.Buffer
	rebuilt.WriteByte('{')
	count := 0
	for _, key := range order {
		value, exists := fields[key]
		if !exists {
			continue
		}
		if count > 0 {
			rebuilt.WriteByte(',')
		}
		encodedKey, _ := json.Marshal(key)
		rebuilt.Write(encodedKey)
		rebuilt.WriteByte(':')
		var valueCompact bytes.Buffer
		if json.Compact(&valueCompact, value) != nil {
			return false
		}
		rebuilt.Write(valueCompact.Bytes())
		count++
	}
	rebuilt.WriteByte('}')
	return count == len(fields) && cryptox.Hash(rebuilt.String()) == digest
}

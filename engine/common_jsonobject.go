// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// rawObject is a JSON object whose members keep their order and raw values; encoding/json sorts
// map keys and drops what a struct does not declare, so neither can rewrite an object losslessly.
type rawObject []rawMember

type rawMember struct {
	key   string
	value json.RawMessage
}

// Parses an object member by member; any other JSON value, null included, is an error.
func (o *rawObject) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	start, err := dec.Token()
	if err != nil {
		return err
	}
	if start != json.Delim('{') {
		return fmt.Errorf("expected JSON object, got %v", start)
	}

	members := rawObject{}
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return err
		}
		key, isString := keyToken.(string)
		if !isString {
			return fmt.Errorf("expected object key, got %v", keyToken)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return fmt.Errorf("failed to parse member %s: %w", key, err)
		}
		members = append(members, rawMember{key: key, value: value})
	}
	*o = members
	return nil
}

// Writes members in their current order with values verbatim.
func (o rawObject) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	keyEncoder := json.NewEncoder(&buf)
	keyEncoder.SetEscapeHTML(false) // the outer encoder applies the caller's escaping to the whole object
	buf.WriteByte('{')
	for i, member := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := keyEncoder.Encode(member.key); err != nil {
			return nil, err
		}
		buf.Truncate(buf.Len() - 1) // Encode appends a newline
		buf.WriteByte(':')
		buf.Write(member.value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

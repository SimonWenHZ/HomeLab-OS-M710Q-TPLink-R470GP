package tplinkr

import "encoding/json"

// tableRows flattens one table out of a data-service reply. The firmware wraps
// every row in its own id-keyed object — [{"host_info_1":{...}},
// {"host_info_2":{...}}] — and answers a single-row table with the bare object
// instead of a list, so both shapes are accepted here.
func tableRows(raw json.RawMessage) []map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err == nil {
		out := make([]map[string]json.RawMessage, 0, len(list))
		for _, item := range list {
			if row := unwrapRow(item); row != nil {
				out = append(out, row)
			}
		}
		return out
	}
	if row := unwrapRow(raw); row != nil {
		return []map[string]json.RawMessage{row}
	}
	return nil
}

// unwrapRow strips the single id key that wraps one row. A row that is already
// flat is returned unchanged.
func unwrapRow(raw json.RawMessage) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || len(obj) == 0 {
		return nil
	}
	// Two keys or more means this already is the row (".name"/".type" markers
	// sit beside the real columns).
	if len(obj) > 1 {
		return obj
	}
	for _, inner := range obj {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(inner, &nested); err == nil && len(nested) > 0 {
			return nested
		}
		return obj
	}
	return obj
}

// field reads one column as a flexible scalar.
func field(row map[string]json.RawMessage, key string) flexValue {
	raw, ok := row[key]
	if !ok || len(raw) == 0 {
		return ""
	}
	var v flexValue
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	return v
}

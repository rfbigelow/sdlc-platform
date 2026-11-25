package scaffold

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// object is a JSON object that keeps its keys in file order, so that
// rewriting a settings file does not reorder what the owner wrote.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

func newObject() *object { return &object{values: map[string]json.RawMessage{}} }

func parseObject(data []byte) (*object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected a JSON object")
	}
	o := newObject()
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := tok.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if _, dup := o.values[key]; !dup {
			o.keys = append(o.keys, key)
		}
		o.values[key] = raw
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("unexpected content after the JSON object")
	}
	return o, nil
}

// child returns the object stored at key, or an empty one if the key is absent.
func (o *object) child(key string) (*object, error) {
	raw, ok := o.values[key]
	if !ok {
		return newObject(), nil
	}
	c, err := parseObject(raw)
	if err != nil {
		return nil, fmt.Errorf("%q: %v", key, err)
	}
	return c, nil
}

// set stores v at key and reports whether that changed the object.
func (o *object) set(key string, v any) (changed bool, err error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return false, err
	}
	if old, ok := o.values[key]; ok {
		var a, b bytes.Buffer
		if json.Compact(&a, old) == nil && json.Compact(&b, raw) == nil && bytes.Equal(a.Bytes(), b.Bytes()) {
			return false, nil
		}
	} else {
		o.keys = append(o.keys, key)
	}
	o.values[key] = raw
	return true, nil
}

func (o *object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(o.values[k])
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// indent renders the object with two-space indentation and a final newline.
func (o *object) indent() ([]byte, error) {
	raw, err := o.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

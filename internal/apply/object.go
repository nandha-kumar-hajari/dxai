package apply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// object is a JSON object that keeps its order and every value it does not
// touch exactly as written.
type object struct {
	keys   []string
	values map[string]json.RawMessage
}

var errComments = errors.New("it has comments, which would be lost")

func parse(raw []byte) (*object, error) {
	o := &object{values: map[string]json.RawMessage{}}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(raw)) == 0 {
		return o, nil
	}
	if !json.Valid(raw) {
		if json.Valid(agent.StripJSONC(raw)) {
			return nil, errComments
		}
		return nil, errors.New("it is not valid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("it does not hold a JSON object")
	}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		key := t.(string)
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		if _, twice := o.values[key]; twice {
			return nil, fmt.Errorf("it has %q twice", key)
		}
		o.set(key, v)
	}
	return o, nil
}

func (o *object) set(key string, v json.RawMessage) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

func (o *object) remove(key string) {
	delete(o.values, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

func (o *object) bytes() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(encode(k))
		b.WriteByte(':')
		b.Write(o.values[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}

func encode(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err) // only strings, lists and maps of them get here
	}
	return bytes.TrimSpace(b.Bytes())
}

// fingerprint ignores spacing and key order, so an app that rewrites its own
// file does not make dxai's entries look edited.
func fingerprint(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return fsx.Hash(encode(v))
}

// indent finds how the file is indented already.
func indent(raw []byte) string {
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		line := raw[i+1:]
		if n := len(line) - len(bytes.TrimLeft(line, " \t")); n > 0 && n <= 8 {
			return string(line[:n])
		}
	}
	return "  "
}

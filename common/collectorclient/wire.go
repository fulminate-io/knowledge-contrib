// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// wireText is s as text a collection carries: valid UTF-8 is returned
// unchanged, and each byte that is not part of valid UTF-8 is written as the
// four characters \xNN, NN being the byte in lowercase hex. No byte is dropped
// and none is replaced with U+FFFD. The same s always gives the same text, so
// an id escaped in a node and in an edge endpoint still matches. A backslash
// sequence already in valid text, such as the four characters \xe9, is left as
// it is, so the escape is not reversible in general: the byte 0xe9 and the
// text \xe9 give the same result.
func wireText(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	const hexDigits = "0123456789abcdef"
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString(`\x`)
			b.WriteByte(hexDigits[s[i]>>4])
			b.WriteByte(hexDigits[s[i]&0x0f])
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// wireMetadata is m with wireText applied to every key and value; m itself
// when every one is valid UTF-8. Two keys that escape to the same text keep
// one value.
func wireMetadata(m map[string]string) map[string]string {
	for k, v := range m {
		if !utf8.ValidString(k) || !utf8.ValidString(v) {
			out := make(map[string]string, len(m))
			for k, v := range m {
				out[wireText(k)] = wireText(v)
			}
			return out
		}
	}
	return m
}

// escaped is m after wireText has been applied, in place, to every string it
// holds: each string field, each element of a string list, each string map key
// and value, in m and in every message it holds.
func escaped[M proto.Message](m M) M {
	escapeStrings(m.ProtoReflect())
	return m
}

// escapeStrings applies wireText in place to every string m holds.
func escapeStrings(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			escapeMap(fd, v.Map())
		case fd.IsList():
			l := v.List()
			for i := range l.Len() {
				switch {
				case fd.Kind() == protoreflect.StringKind:
					l.Set(i, protoreflect.ValueOfString(wireText(l.Get(i).String())))
				case fd.Message() != nil:
					escapeStrings(l.Get(i).Message())
				}
			}
		case fd.Kind() == protoreflect.StringKind:
			if s := wireText(v.String()); s != v.String() {
				m.Set(fd, protoreflect.ValueOfString(s))
			}
		case fd.Message() != nil:
			escapeStrings(v.Message())
		}
		return true
	})
}

// escapeMap applies wireText in place to every string key and value of mp, a
// map field fd describes, and escapeStrings to every message value.
func escapeMap(fd protoreflect.FieldDescriptor, mp protoreflect.Map) {
	type entry struct {
		k protoreflect.MapKey
		v protoreflect.Value
	}
	var entries []entry
	mp.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		entries = append(entries, entry{k, v})
		return true
	})
	for _, e := range entries {
		switch {
		case fd.MapValue().Kind() == protoreflect.StringKind:
			e.v = protoreflect.ValueOfString(wireText(e.v.String()))
		case fd.MapValue().Message() != nil:
			escapeStrings(e.v.Message())
		}
		if fd.MapKey().Kind() == protoreflect.StringKind {
			if s := wireText(e.k.String()); s != e.k.String() {
				mp.Clear(e.k)
				e.k = protoreflect.ValueOfString(s).MapKey()
			}
		}
		mp.Set(e.k, e.v)
	}
}

// SPDX-License-Identifier: MIT

package session_test

import (
	"github.com/Pi-in-Go/PiG/durable/core/jv"
)

// obj builds an object from alternating keys and values.
func obj(kv ...any) *jv.Object {
	o := jv.NewObjectCap(len(kv) / 2)
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// get reads one field; gstr and gint read a string and an int64 field.
func get(o *jv.Object, k string) any     { v, _ := o.Get(k); return v }
func gstr(o *jv.Object, k string) string { s, _ := get(o, k).(string); return s }
func gint(o *jv.Object, k string) int64 {
	f, _ := get(o, k).(float64)
	return int64(f)
}

package arena

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// JSONRoundTrip returns st marshalled and unmarshalled again: the copy the
// runtime gets back from Postgres, and the reference a hand-written clone
// must match.
func JSONRoundTrip(t testing.TB, st engine.GameState) engine.GameState {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var out engine.GameState
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// CheckEngineClone checks the clone of an engine-backed bot state (the
// generic one bot.NewBotState wraps): see CheckJSONClone.
func CheckEngineClone(t testing.TB, st engine.GameState) {
	t.Helper()
	CheckJSONClone(t, bot.NewBotState(st))
}

// CheckJSONClone checks a bot state whose Clone copies the engine state: the
// clone must equal the JSON round-trip of s exactly (same values, same Go
// types) and share nothing with s.
func CheckJSONClone(t testing.TB, s bot.BotGameState) {
	t.Helper()
	st := s.EngineState()
	clone := s.Clone().EngineState()
	if want := JSONRoundTrip(t, st); !reflect.DeepEqual(clone, want) {
		t.Fatalf("clone differs from the JSON round-trip:\nclone: %s\njson:  %s", Dump(clone), Dump(want))
	}
	checkUnshared(t, st, clone)
}

// CheckSimClone checks a game's own simulation state: the clone must hold
// the same fields as s, render to the same engine state once both go
// through JSON, and share nothing with s.
func CheckSimClone(t testing.TB, s bot.BotGameState) {
	t.Helper()
	clone := s.Clone()
	if a, b := JSONRoundTrip(t, s.EngineState()), JSONRoundTrip(t, clone.EngineState()); !reflect.DeepEqual(a, b) {
		t.Fatalf("clone renders a different engine state:\norig:  %s\nclone: %s", Dump(a), Dump(b))
	}
	CheckIndependent(t, s, clone)
}

// CheckIndependent fails if clone does not hold the same content as orig, or
// if mutating everything reachable from clone (every map, slice, array and
// struct field, exported or not) changes orig. Under -race any shared memory
// is also reported as a data race.
func CheckIndependent(t testing.TB, orig, clone any) {
	t.Helper()
	if a, b := Dump(orig), Dump(clone); a != b {
		t.Fatalf("clone content differs:\norig:  %s\nclone: %s", a, b)
	}
	checkUnshared(t, orig, clone)
}

// checkUnshared mutates clone and fails if orig changed. Under -race the
// mutation runs on another goroutine while orig is read, so shared memory is
// also reported as a data race; without the detector it runs inline, since
// a concurrent write to a shared map would crash the test binary instead.
func checkUnshared(t testing.TB, orig, clone any) {
	t.Helper()
	before := Dump(orig)
	concurrent := before
	if raceEnabled {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			Mutate(clone)
		}()
		concurrent = Dump(orig)
		wg.Wait()
	} else {
		Mutate(clone)
	}
	if after := Dump(orig); after != before || concurrent != before {
		t.Fatalf("mutating the clone changed the original:\nbefore: %s\nafter:  %s", before, after)
	}
}

// Dump renders every value reachable from v, following pointers and reading
// unexported fields, with map keys sorted. Two values with equal dumps hold
// equal data, whatever their addresses. Nil and empty slices or maps dump
// alike; CheckJSONClone compares engine states exactly instead.
func Dump(v any) string {
	var b strings.Builder
	dump(&b, reflect.ValueOf(v), map[uintptr]bool{})
	return b.String()
}

func dump(b *strings.Builder, v reflect.Value, seen map[uintptr]bool) {
	if !v.IsValid() {
		b.WriteString("<nil>")
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			b.WriteString("nil")
			return
		}
		if seen[v.Pointer()] {
			b.WriteString("<cycle>")
			return
		}
		seen[v.Pointer()] = true
		b.WriteString("&")
		dump(b, v.Elem(), seen)
		delete(seen, v.Pointer())
	case reflect.Interface:
		if v.IsNil() {
			b.WriteString("nil")
			return
		}
		fmt.Fprintf(b, "(%s)", v.Elem().Type())
		dump(b, v.Elem(), seen)
	case reflect.Struct:
		b.WriteString(v.Type().String() + "{")
		for i := 0; i < v.NumField(); i++ {
			b.WriteString(v.Type().Field(i).Name + ":")
			dump(b, v.Field(i), seen)
			b.WriteString(" ")
		}
		b.WriteString("}")
	case reflect.Slice, reflect.Array:
		// A nil slice dumps like an empty one: rules code only reads len.
		b.WriteString("[")
		for i := 0; i < v.Len(); i++ {
			dump(b, v.Index(i), seen)
			b.WriteString(" ")
		}
		b.WriteString("]")
	case reflect.Map:
		keys := v.MapKeys()
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			var kb strings.Builder
			dump(&kb, k, seen)
			kb.WriteString("=")
			dump(&kb, v.MapIndex(k), seen)
			parts = append(parts, kb.String())
		}
		sort.Strings(parts)
		b.WriteString("map[" + strings.Join(parts, " ") + "]")
	case reflect.Bool:
		fmt.Fprintf(b, "%t", v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		fmt.Fprintf(b, "%d", v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		fmt.Fprintf(b, "%d", v.Uint())
	case reflect.Float32, reflect.Float64:
		fmt.Fprintf(b, "%v", v.Float())
	case reflect.String:
		fmt.Fprintf(b, "%q", v.String())
	default:
		fmt.Fprintf(b, "<%s>", v.Kind())
	}
}

// Mutate changes every scalar reachable from v and adds a key to every
// string-keyed map, so any memory v shares with another value shows up as a
// change there. v must hold a pointer or a reference type (map, slice).
func Mutate(v any) {
	mutate(reflect.ValueOf(v), map[visit]bool{})
}

// settable makes an unexported struct field writable. Test-only: it lets the
// check reach simulation states whose fields are all unexported.
func settable(v reflect.Value) reflect.Value {
	if v.CanSet() || !v.CanAddr() {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem() //nolint:gosec // G103: test-only clone check, the address comes from an addressable reflect.Value
}

// visit keys a pointer or map already mutated. The type is part of the key:
// a struct and its first field share an address but both need a visit.
type visit struct {
	addr uintptr
	typ  reflect.Type
}

func mutate(v reflect.Value, seen map[visit]bool) {
	if !v.IsValid() {
		return
	}
	v = settable(v)
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || seen[visit{v.Pointer(), v.Type()}] {
			return
		}
		seen[visit{v.Pointer(), v.Type()}] = true
		mutate(v.Elem(), seen)
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		inner := v.Elem()
		switch inner.Kind() {
		case reflect.Map, reflect.Slice, reflect.Pointer:
			mutate(inner, seen)
		default:
			if v.CanSet() {
				cp := reflect.New(inner.Type()).Elem()
				cp.Set(inner)
				mutate(cp, seen)
				v.Set(cp)
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			mutate(v.Field(i), seen)
		}
	case reflect.Slice:
		if v.IsNil() {
			return
		}
		for i := 0; i < v.Len(); i++ {
			mutate(v.Index(i), seen)
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			mutate(v.Index(i), seen)
		}
	case reflect.Map:
		if v.IsNil() || seen[visit{v.Pointer(), v.Type()}] {
			return
		}
		seen[visit{v.Pointer(), v.Type()}] = true
		for _, k := range v.MapKeys() {
			val := v.MapIndex(k)
			cp := reflect.New(val.Type()).Elem()
			cp.Set(val)
			mutate(cp, seen)
			v.SetMapIndex(k, cp)
		}
		if v.Type().Key().Kind() == reflect.String {
			k := reflect.New(v.Type().Key()).Elem()
			k.SetString("~mutated")
			v.SetMapIndex(k, reflect.Zero(v.Type().Elem()))
		}
	case reflect.Bool:
		if v.CanSet() {
			v.SetBool(!v.Bool())
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.CanSet() {
			v.SetInt(v.Int() ^ 1)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.CanSet() {
			v.SetUint(v.Uint() ^ 1)
		}
	case reflect.Float32, reflect.Float64:
		if v.CanSet() {
			v.SetFloat(v.Float() + 1)
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(v.String() + "~")
		}
	}
}

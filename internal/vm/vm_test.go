package vm

import (
	"strings"
	"testing"
)

func TestFormatValue(t *testing.T) {
	arr := &Array{Items: []Value{1.0, "two", true, nil}}
	m := NewMap()
	m.Set("a", 1.0)
	m.Set("b", &Array{Items: []Value{"x"}})
	cases := []struct {
		in   Value
		want string
	}{
		{nil, "nil"},
		{true, "true"},
		{false, "false"},
		{3.0, "3"},
		{1.5, "1.5"},
		{-0.25, "-0.25"},
		{1000000.0, "1000000"},
		{"hello", "hello"},
		{arr, `[1, "two", true, nil]`},
		{m, `{"a": 1, "b": ["x"]}`},
	}
	for _, tc := range cases {
		if got := FormatValue(tc.in); got != tc.want {
			t.Errorf("FormatValue(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTypeName(t *testing.T) {
	cases := []struct {
		in   Value
		want string
	}{
		{nil, "nil"},
		{true, "bool"},
		{1.0, "number"},
		{"s", "string"},
		{&Array{}, "array"},
		{NewMap(), "map"},
		{&Closure{}, "function"},
		{&Native{}, "function"},
	}
	for _, tc := range cases {
		if got := TypeName(tc.in); got != tc.want {
			t.Errorf("TypeName(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTruthy(t *testing.T) {
	if Truthy(nil) || Truthy(false) {
		t.Error("nil and false must be falsy")
	}
	for _, v := range []Value{true, 0.0, "", &Array{}, NewMap()} {
		if !Truthy(v) {
			t.Errorf("Truthy(%#v) = false, want true", v)
		}
	}
}

func TestEqual(t *testing.T) {
	if !Equal(nil, nil) || Equal(nil, false) {
		t.Error("nil equality is wrong")
	}
	if !Equal(1.0, 1.0) || Equal(1.0, "1") {
		t.Error("number equality is wrong")
	}
	a := &Array{Items: []Value{1.0, "x", &Array{Items: []Value{true}}}}
	b := &Array{Items: []Value{1.0, "x", &Array{Items: []Value{true}}}}
	c := &Array{Items: []Value{1.0, "x"}}
	if !Equal(a, b) || Equal(a, c) {
		t.Error("deep array equality is wrong")
	}
	m1 := NewMap()
	m1.Set("a", 1.0)
	m1.Set("b", a)
	m2 := NewMap()
	m2.Set("b", b)
	m2.Set("a", 1.0)
	if !Equal(m1, m2) {
		t.Error("maps with equal content should be equal regardless of key order")
	}
	cl := &Closure{}
	if !Equal(cl, cl) || Equal(cl, &Closure{}) {
		t.Error("closures should compare by identity")
	}
}

func TestMapOrderAndOverwrite(t *testing.T) {
	m := NewMap()
	m.Set("z", 1.0)
	m.Set("a", 2.0)
	m.Set("z", 3.0)
	if strings.Join(m.Keys, ",") != "z,a" {
		t.Errorf("keys = %v, want [z a]", m.Keys)
	}
	if v, ok := m.Get("z"); !ok || v != 3.0 {
		t.Errorf("Get(z) = %v, %v", v, ok)
	}
	if _, ok := m.Get("missing"); ok {
		t.Error("missing key reported as present")
	}
}

func TestRuntimeErrorFormat(t *testing.T) {
	err := &RuntimeError{
		Msg:   "division by zero",
		Trace: []Frame{{Func: "inner", Line: 4}, {Func: "<main>", Line: 9}},
	}
	want := "runtime error: division by zero\n  at inner (line 4)\n  at <main> (line 9)"
	if err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestFormatNumberSpecialValues(t *testing.T) {
	if got := formatNumber(1e30); !strings.Contains(got, "e+30") {
		t.Errorf("large number = %q, want exponent form", got)
	}
	if got := formatNumber(0.0000001); !strings.Contains(got, "e-07") {
		t.Errorf("small number = %q, want exponent form", got)
	}
	if got := formatNumber(42); got != "42" {
		t.Errorf("42 = %q", got)
	}
}

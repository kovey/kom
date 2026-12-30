package meta

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc"
)

type sampleReq struct {
	Name string `json:"name"`
}

type sampleSvc struct{}

func (s *sampleSvc) Desc() *grpc.ServiceDesc {
	return &grpc.ServiceDesc{
		ServiceName: "meta.Sample",
		Methods: []grpc.MethodDesc{
			{MethodName: "Echo"},
			{MethodName: "Ptr"},
			{MethodName: "SliceMap"},
			{MethodName: "AnyArg"},
			{MethodName: "ValueOuts"},
			{MethodName: "ErrOut"},
			{MethodName: "NilPtr"},
			{MethodName: "Panic"},
			{MethodName: "Missing"},
		},
		Metadata: "sample.proto",
	}
}

func (s *sampleSvc) Echo(ctx context.Context, req sampleReq) (string, error) {
	if ctx == nil {
		return "no-ctx", nil
	}
	return "hello " + req.Name, nil
}

func (s *sampleSvc) Ptr(ctx context.Context, req *sampleReq) (*sampleReq, error) {
	if req == nil {
		return nil, nil
	}
	if req.Name == "nil" {
		return nil, nil
	}
	return &sampleReq{Name: "pong:" + req.Name}, nil
}

func (s *sampleSvc) SliceMap(nums []int, tags map[string]string) []int {
	if len(tags) > 0 {
		return append(nums, len(tags))
	}
	return nums
}

func (s *sampleSvc) AnyArg(v any) any {
	return v
}

func (s *sampleSvc) ValueOuts() (int, string, bool) {
	return 7, "seven", true
}

func (s *sampleSvc) ErrOut(fail bool) error {
	if fail {
		return &sampleError{msg: "boom"}
	}
	return nil
}

func (s *sampleSvc) NilPtr() *sampleReq {
	return nil
}

func (s *sampleSvc) Panic() string {
	panic("kapow")
}

type sampleError struct{ msg string }

func (e *sampleError) Error() string { return e.msg }

type nilDescSvc struct{}

func (n *nilDescSvc) Desc() *grpc.ServiceDesc { return nil }

type emptyNameSvc struct{}

func (e *emptyNameSvc) Desc() *grpc.ServiceDesc {
	return &grpc.ServiceDesc{ServiceName: "", Methods: []grpc.MethodDesc{{MethodName: "Nop"}}}
}

func (e *emptyNameSvc) Nop() {}

func TestDevNewStructParsesArgs(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	if st.Name != "meta.Sample" {
		t.Fatalf("Name = %q", st.Name)
	}
	if st.Short != "m" {
		t.Fatalf("Short = %q, want m", st.Short)
	}
	if len(st.Funcs) != 9 {
		t.Fatalf("Funcs = %d, want 9", len(st.Funcs))
	}

	echo := st.Get("Echo")
	if echo == nil {
		t.Fatal("Echo func missing")
	}
	if len(echo.InArgs) != 2 || len(echo.OutArgs) != 2 {
		t.Fatalf("Echo args = %d/%d", len(echo.InArgs), len(echo.OutArgs))
	}
	if echo.InArgs[0].TypeName != "context.Context" {
		t.Fatalf("ctx type = %q", echo.InArgs[0].TypeName)
	}
	if !strings.Contains(echo.InArgs[1].TypeName, "sampleReq") {
		t.Fatalf("req type = %q", echo.InArgs[1].TypeName)
	}
	if echo.InArgs[1].Default != "{}" {
		t.Fatalf("struct default = %q, want {}", echo.InArgs[1].Default)
	}
	if echo.OutArgs[0].ArgName != "" || echo.OutArgs[0].TypeName != "string" {
		t.Fatalf("out0 = %+v", echo.OutArgs[0])
	}
	if echo.OutArgs[0].Default != `""` {
		t.Fatalf("string default = %q", echo.OutArgs[0].Default)
	}
	if echo.OutMaxIndex != 1 {
		t.Fatalf("OutMaxIndex = %d, want 1", echo.OutMaxIndex)
	}

	ptr := st.Get("Ptr")
	if !strings.HasPrefix(ptr.InArgs[1].TypeName, "*") || !strings.Contains(ptr.InArgs[1].TypeName, "sampleReq") {
		t.Fatalf("pointer type = %q", ptr.InArgs[1].TypeName)
	}
	if ptr.InArgs[1].Default != "{}" {
		t.Fatalf("pointer default = %q", ptr.InArgs[1].Default)
	}
	if ptr.OutArgs[0].TypeName == "" || !strings.HasPrefix(ptr.OutArgs[0].TypeName, "*") {
		t.Fatalf("pointer out type = %q", ptr.OutArgs[0].TypeName)
	}

	slice := st.Get("SliceMap")
	if slice.InArgs[0].TypePrefix != "[]" || slice.InArgs[0].TypeName != "int" || slice.InArgs[0].Default != "[]" {
		t.Fatalf("slice arg = %+v", slice.InArgs[0])
	}
	if slice.InArgs[1].TypePrefix != "map[string]" || slice.InArgs[1].TypeName != "string" || slice.InArgs[1].Default != "{}" {
		t.Fatalf("map arg = %+v", slice.InArgs[1])
	}
	if slice.OutArgs[0].TypePrefix != "[]" || slice.OutArgs[0].TypeName != "int" {
		t.Fatalf("slice out = %+v", slice.OutArgs[0])
	}

	anyArg := st.Get("AnyArg")
	if anyArg.InArgs[0].Default != "null" {
		t.Fatalf("interface default = %q, want null", anyArg.InArgs[0].Default)
	}
	valueOuts := st.Get("ValueOuts")
	if valueOuts.OutArgs[0].Default != "0" || valueOuts.OutArgs[1].Default != `""` || valueOuts.OutArgs[2].Default != "false" {
		t.Fatalf("value out defaults = %q/%q/%q", valueOuts.OutArgs[0].Default, valueOuts.OutArgs[1].Default, valueOuts.OutArgs[2].Default)
	}
	if st.Get("ErrOut").OutArgs[0].TypeName != "error" {
		t.Fatalf("error out type = %q", st.Get("ErrOut").OutArgs[0].TypeName)
	}
}

func TestDevParseArgsAndCall(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	echo := st.Get("Echo")
	reqName := echo.InArgs[1].ArgName
	ctx := context.WithValue(context.Background(), struct{}{}, "v")

	args, err := echo.ParseArgs(ctx, map[string]string{reqName: `{"name":"alice"}`})
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	if args[0] != ctx {
		t.Fatalf("ctx not injected")
	}
	req, ok := args[1].(sampleReq)
	if !ok || req.Name != "alice" {
		t.Fatalf("req = %#v", args[1])
	}
	outs, err := echo.Call(args)
	if err != nil {
		t.Fatalf("Call error: %v", err)
	}
	if len(outs) != 2 || outs[0].Value != "hello alice" || outs[1].Value != "nil" {
		t.Fatalf("outs = %#v", outs)
	}

	// Missing and empty values fall back to defaults.
	args, err = echo.ParseArgs(ctx, map[string]string{})
	if err != nil {
		t.Fatalf("ParseArgs default error: %v", err)
	}
	if args[1].(sampleReq).Name != "" {
		t.Fatalf("default req = %#v", args[1])
	}
	args, err = echo.ParseArgs(ctx, map[string]string{reqName: ""})
	if err != nil {
		t.Fatalf("ParseArgs empty error: %v", err)
	}
	if args[1].(sampleReq).Name != "" {
		t.Fatalf("empty default req = %#v", args[1])
	}

	if _, err := echo.ParseArgs(ctx, map[string]string{reqName: "{"}); err == nil {
		t.Fatal("expected json error")
	}
}

func TestDevParseArgsPointerAndCall(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	ptr := st.Get("Ptr")
	reqName := ptr.InArgs[1].ArgName

	args, err := ptr.ParseArgs(context.Background(), map[string]string{reqName: `{"name":"bob"}`})
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	req, ok := args[1].(*sampleReq)
	if !ok || req.Name != "bob" {
		t.Fatalf("ptr arg = %#v", args[1])
	}
	outs, err := ptr.Call(args)
	if err != nil {
		t.Fatalf("Call error: %v", err)
	}
	if len(outs) != 2 {
		t.Fatalf("outs len = %d", len(outs))
	}
	got, ok := outs[0].Value.(*sampleReq)
	if !ok || got.Name != "pong:bob" {
		t.Fatalf("out0 = %#v", outs[0].Value)
	}
	if outs[1].Value != "nil" {
		t.Fatalf("out1 = %#v", outs[1].Value)
	}

	args, err = ptr.ParseArgs(context.Background(), map[string]string{})
	if err != nil {
		t.Fatalf("default ParseArgs error: %v", err)
	}
	if args[1].(*sampleReq).Name != "" {
		t.Fatalf("default ptr = %#v", args[1])
	}

	args, _ = ptr.ParseArgs(context.Background(), map[string]string{reqName: `{"name":"nil"}`})
	outs, err = ptr.Call(args)
	if err != nil {
		t.Fatalf("Call nil error: %v", err)
	}
	if outs[0].Value != "nil" {
		t.Fatalf("nil ptr out = %#v", outs[0].Value)
	}
}

func TestDevParseArgsSliceMapAny(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	slice := st.Get("SliceMap")
	args, err := slice.ParseArgs(context.Background(), map[string]string{
		slice.InArgs[0].ArgName: "[1,2,3]",
		slice.InArgs[1].ArgName: `{"a":"b"}`,
	})
	if err != nil {
		t.Fatalf("ParseArgs error: %v", err)
	}
	if !reflect.DeepEqual(args[0], []int{1, 2, 3}) {
		t.Fatalf("nums = %#v", args[0])
	}
	if !reflect.DeepEqual(args[1], map[string]string{"a": "b"}) {
		t.Fatalf("tags = %#v", args[1])
	}
	outs, err := slice.Call(args)
	if err != nil {
		t.Fatalf("Call error: %v", err)
	}
	if !reflect.DeepEqual(outs[0].Value, []int{1, 2, 3, 1}) {
		t.Fatalf("out = %#v", outs[0].Value)
	}
	if outs[0].TypePrefix != "[]" || outs[0].TypeName != "int" {
		t.Fatalf("out meta = %+v", outs[0])
	}

	anyArg := st.Get("AnyArg")
	args, err = anyArg.ParseArgs(context.Background(), map[string]string{})
	if err != nil {
		t.Fatalf("any default error: %v", err)
	}
	outs, err = anyArg.Call(args)
	if err != nil {
		t.Fatalf("any Call error: %v", err)
	}
	if outs[0].Value != "nil" {
		t.Fatalf("any out = %#v", outs[0].Value)
	}
	args, _ = anyArg.ParseArgs(context.Background(), map[string]string{anyArg.InArgs[0].ArgName: `"hello"`})
	outs, err = anyArg.Call(args)
	if err != nil || outs[0].Value != "hello" {
		t.Fatalf("any Call = %#v, %v", outs, err)
	}
}

func TestDevCallValueOutsAndErrors(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	outs, err := st.Call("ValueOuts", nil)
	if err != nil {
		t.Fatalf("ValueOuts error: %v", err)
	}
	if len(outs) != 3 || outs[0].Value != 7 || outs[1].Value != "seven" || outs[2].Value != true {
		t.Fatalf("ValueOuts = %#v", outs)
	}

	errOut := st.Get("ErrOut")
	outs, err = errOut.Call([]any{true})
	if err != nil {
		t.Fatalf("ErrOut(true) error: %v", err)
	}
	if outs[0].Value != "boom" || outs[0].TypeName != "error" {
		t.Fatalf("ErrOut(true) = %#v", outs[0])
	}
	outs, err = errOut.Call([]any{false})
	if err != nil {
		t.Fatalf("ErrOut(false) error: %v", err)
	}
	if outs[0].Value != "nil" {
		t.Fatalf("ErrOut(false) = %#v", outs[0])
	}

	outs, err = st.Call("NilPtr", nil)
	if err != nil || outs[0].Value != "nil" {
		t.Fatalf("NilPtr = %#v, %v", outs, err)
	}

	if _, err := st.Call("Panic", nil); err == nil {
		t.Fatal("expected panic error")
	}
	if _, err := st.Call("Missing", nil); err == nil {
		t.Fatal("expected missing implementation error")
	}
	if _, err := st.Call("NoSuch", nil); err == nil {
		t.Fatal("expected unknown method error")
	}

	echo := st.Get("Echo")
	if _, err := echo.Call([]any{}); err == nil {
		t.Fatal("expected arg count error")
	}
	if _, err := echo.Call([]any{context.Background(), "wrong"}); err == nil {
		t.Fatal("expected arg type error")
	}
}

func TestDevStructEdgeCases(t *testing.T) {
	if st := NewStruct(nil); st == nil || st.Name != "" {
		t.Fatalf("NewStruct(nil) = %#v", st)
	}
	if st := NewStruct(&nilDescSvc{}); st == nil || st.Name != "" || len(st.Funcs) != 0 {
		t.Fatalf("NewStruct(nil desc) = %#v", st)
	}
	st := NewStruct(&emptyNameSvc{})
	if st.Name != "" || st.Short != "" {
		t.Fatalf("empty name struct = %#v", st)
	}
	if st.Get("Nop") == nil {
		t.Fatal("Nop missing")
	}
}

func TestDevArgValAndHelpers(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	ptr := st.Get("Ptr")
	if _, ok := ptr.InArgs[1].Val().(*sampleReq); !ok {
		t.Fatalf("pointer Val = %#v", ptr.InArgs[1].Val())
	}
	echo := st.Get("Echo")
	if _, ok := echo.InArgs[1].Val().(*sampleReq); !ok {
		t.Fatalf("value Val = %#v", echo.InArgs[1].Val())
	}
	empty := &Arg{}
	if empty.Val() != nil {
		t.Fatalf("nil typ Val = %#v", empty.Val())
	}
	if _, err := parseArgValue(empty, nil); err == nil {
		t.Fatal("expected invalid type error")
	}
}

func TestDevFuncHelpers(t *testing.T) {
	st := NewStruct(&sampleSvc{})
	echo := st.Get("Echo")
	if echo.Get(echo.InArgs[1].ArgName) == nil {
		t.Fatal("Get existing arg returned nil")
	}
	if echo.Get("nope") != nil {
		t.Fatal("Get missing arg should be nil")
	}
	html := echo.DoHtml("q", "m", "v1")
	if html.Name != "Echo" || html.Struct != "meta.Sample" || html.Q != "q" || html.M != "m" || html.Version != "v1" {
		t.Fatalf("DoHtml = %#v", html)
	}
	if FirstUpper("") != "" || FirstLower("") != "" {
		t.Fatal("FirstUpper/FirstLower empty mismatch")
	}
	if FirstUpper("abc") != "Abc" || FirstLower("ABC") != "aBC" {
		t.Fatal("FirstUpper/FirstLower ascii mismatch")
	}
	if FirstUpper("éx") != "Éx" || FirstLower("Éx") != "éx" {
		t.Fatal("FirstUpper/FirstLower unicode mismatch")
	}
	if FirstUpper("中a") != "中a" {
		t.Fatal("FirstUpper multibyte changed unexpectedly")
	}
}

func TestDevDefaultFor(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{"", `""`},
		{false, "false"},
		{int64(0), "0"},
		{uint(0), "0"},
		{float64(0), "0"},
		{[]int(nil), "[]"},
		{map[string]int(nil), "{}"},
		{struct{}{}, "{}"},
		{(*sampleReq)(nil), "{}"},
		{make(chan int), "null"},
	}
	for _, tc := range cases {
		if got := defaultFor(reflect.TypeOf(tc.value)); got != tc.want {
			t.Fatalf("defaultFor(%T) = %q, want %q", tc.value, got, tc.want)
		}
	}
	if got := defaultFor(reflect.TypeOf((*any)(nil)).Elem()); got != "null" {
		t.Fatalf("defaultFor(interface) = %q, want null", got)
	}
	if got := defaultFor(nil); got != "null" {
		t.Fatalf("defaultFor(nil) = %q, want null", got)
	}
}

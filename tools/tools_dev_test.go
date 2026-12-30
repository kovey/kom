package tools

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDevCdkGeneratesDistinctCodes(t *testing.T) {
	start := time.Now()
	res := Cdk(10, 8)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Cdk took too long: %s", elapsed)
	}
	if len(res) != 10 {
		t.Fatalf("Cdk returned %d codes, want 10", len(res))
	}
	allowed := make(map[byte]bool)
	for i := 0; i < len(chars); i++ {
		allowed[chars[i]] = true
	}
	for code := range res {
		if len(code) != 8 {
			t.Fatalf("code %q len = %d, want 8", code, len(code))
		}
		for i := 0; i < len(code); i++ {
			if !allowed[code[i]] {
				t.Fatalf("code %q contains invalid char %q", code, code[i])
			}
		}
	}
}

func TestDevCdkInvalidArgs(t *testing.T) {
	cases := []struct {
		num    int32
		length int
	}{
		{0, 8},
		{-1, 8},
		{4, 0},
		{4, -3},
		{100, 1},     // exceeds 54^1 capacity
		{1000000, 1}, // exceeds capacity
		{2, 100},     // normal, tiny num
	}
	for _, tc := range cases {
		start := time.Now()
		res := Cdk(tc.num, tc.length)
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("Cdk(%d,%d) took too long: %s", tc.num, tc.length, elapsed)
		}
		if tc.num <= 0 || tc.length <= 0 {
			if len(res) != 0 {
				t.Fatalf("Cdk(%d,%d) = %d entries, want 0", tc.num, tc.length, len(res))
			}
		}
		if tc.num == 100 && tc.length == 1 {
			if len(res) != 0 {
				t.Fatalf("Cdk over capacity returned %d entries, want 0", len(res))
			}
		}
	}
}

func TestDevCdkCapacity(t *testing.T) {
	if got := capacity(0); got != 1 {
		t.Fatalf("capacity(0) = %d, want 1", got)
	}
	if got := capacity(1); got != uint64(len(chars)) {
		t.Fatalf("capacity(1) = %d, want %d", got, len(chars))
	}
	if got := capacity(100); got != ^uint64(0) {
		t.Fatalf("capacity(100) = %d, want max uint64", got)
	}
}

func TestDevCdkSingle(t *testing.T) {
	code, err := cdk(0)
	if err != nil || code != "" {
		t.Fatalf("cdk(0) = %q, %v", code, err)
	}
	code, err = cdk(5)
	if err != nil || len(code) != 5 {
		t.Fatalf("cdk(5) = %q, %v", code, err)
	}
}

func TestDevJsonHelpers(t *testing.T) {
	if got := ArrToJson([]int{1, 2}); got != "[1,2]" {
		t.Fatalf("ArrToJson = %q", got)
	}
	if got := MapToJson(map[string]int{"a": 1}); got != `{"a":1}` {
		t.Fatalf("MapToJson = %q", got)
	}
	if got := StructToJson(struct {
		Name string `json:"name"`
	}{Name: "kom"}); got != `{"name":"kom"}` {
		t.Fatalf("StructToJson = %q", got)
	}

	ch := make(chan int)
	if got := ArrToJson([]chan int{ch}); got != "[]" {
		t.Fatalf("ArrToJson error fallback = %q", got)
	}
	if got := MapToJson(map[string]chan int{"a": ch}); got != "{}" {
		t.Fatalf("MapToJson error fallback = %q", got)
	}
	if got := StructToJson(struct {
		C chan int
	}{C: ch}); got != "{}" {
		t.Fatalf("StructToJson error fallback = %q", got)
	}

	var decoded map[string]int
	if err := json.Unmarshal([]byte(MapToJson(map[string]int{"a": 2})), &decoded); err != nil || decoded["a"] != 2 {
		t.Fatalf("MapToJson output not valid JSON: %v, %v", decoded, err)
	}
}

func TestDevDateTime(t *testing.T) {
	if got := DateTime(0); got != "" {
		t.Fatalf("DateTime(0) = %q, want empty", got)
	}
	if got := DateTime(-10); got != "" {
		t.Fatalf("DateTime(-10) = %q, want empty", got)
	}
	got := DateTime(1700000000)
	if got == "" {
		t.Fatal("DateTime(1700000000) is empty")
	}
	if _, err := time.ParseInLocation(time.DateTime, got, time.Local); err != nil {
		t.Fatalf("DateTime output %q not in DateTime format: %v", got, err)
	}
}

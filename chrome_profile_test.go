package main

import (
	"reflect"
	"testing"
)

func TestValidProfileEmail(t *testing.T) {
	tt := []struct {
		email string
		want  bool
	}{
		{"retso.huang@ikala.ai", true},
		{"你好@gmail.com", true},
		{"", false},
		{"nobody", false},
		{"@example.com", false},
		{"nobody@", false},
		{"a@b@example.com", false},
		{"no body@example.com", false},
		{"nobody@example.com\n", false},
		{"nobody@exam\x00ple.com", false},
	}

	for _, tc := range tt {
		if got := validProfileEmail(tc.email); got != tc.want {
			t.Errorf("validProfileEmail(%q) = %v, want %v", tc.email, got, tc.want)
		}
	}
}

func TestChromeProfileArgs_SelectsTheProfileByEmailThenTheURL(t *testing.T) {
	got := chromeProfileArgs("retso.huang@ikala.ai", "https://example.com/x")
	want := []string{"--profile-email=retso.huang@ikala.ai", "https://example.com/x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chromeProfileArgs = %v, want %v", got, want)
	}
}

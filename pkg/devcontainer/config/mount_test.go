package config

import (
	"encoding/json"
	"testing"
)

func TestParseMount_PreservesEqualsInValue(t *testing.T) {
	mount := ParseMount("type=volume,source=my-cache=1,target=/cache")

	if mount.Type != "volume" {
		t.Fatalf("expected type volume, got %q", mount.Type)
	}
	if mount.Source != "my-cache=1" {
		t.Fatalf("expected source my-cache=1, got %q", mount.Source)
	}
	if mount.Target != "/cache" {
		t.Fatalf("expected target /cache, got %q", mount.Target)
	}
}

func TestParseMount_InvalidSegmentDoesNotPanic(t *testing.T) {
	mount := ParseMount("type=volume,readonly,target=/cache")

	if len(mount.Other) != 1 || mount.Other[0] != "readonly" {
		t.Fatalf("expected readonly in other, got %#v", mount.Other)
	}
}

func TestMountIsReadOnly(t *testing.T) {
	tests := []struct {
		mount string
		want  bool
	}{
		{"type=bind,source=/a,target=/b", false},
		{"type=bind,source=/a,target=/b,readonly", true},
		{"type=bind,source=/a,target=/b,ro", true},
		{"type=bind,source=/a,target=/b,readonly=true", true},
		{"type=bind,source=/a,target=/b,readonly=1", true},
		{"type=bind,source=/a,target=/b,ro=true", true},
		{"type=bind,source=/a,target=/b,readonly=false", false},
		{"type=bind,source=/a,target=/b,ro=0", false},
		{"type=bind,source=/a,target=/b,readonly=yes", true},
		{"type=bind,source=/a,target=/b,readonly-ish", false},
		{"type=bind,source=/a,target=/b,consistency=cached,readonly", true},
	}

	for _, tt := range tests {
		t.Run(tt.mount, func(t *testing.T) {
			mount := ParseMount(tt.mount)
			if got := mount.IsReadOnly(); got != tt.want {
				t.Fatalf("IsReadOnly() = %v, want %v (other: %#v)", got, tt.want, mount.Other)
			}
		})
	}
}

func TestMountUnmarshalJSON_ReadOnly(t *testing.T) {
	tests := []struct {
		name string
		json string
		want bool
	}{
		{"string readonly", `"source=/a,target=/b,type=bind,readonly"`, true},
		{"string readonly=true", `"source=/a,target=/b,type=bind,readonly=true"`, true},
		{"string writable", `"source=/a,target=/b,type=bind"`, false},
		{
			"object readonly true",
			`{"source":"/a","target":"/b","type":"bind","readonly":true}`,
			true,
		},
		{"object ro true", `{"source":"/a","target":"/b","type":"bind","ro":true}`, true},
		{
			"object readonly false",
			`{"source":"/a","target":"/b","type":"bind","readonly":false}`,
			false,
		},
		{"object without readonly", `{"source":"/a","target":"/b","type":"bind"}`, false},
		{
			"object other readonly",
			`{"source":"/a","target":"/b","type":"bind","other":["readonly"]}`,
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mount Mount
			if err := json.Unmarshal([]byte(tt.json), &mount); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if mount.Source != "/a" || mount.Target != "/b" || mount.Type != "bind" {
				t.Fatalf("unexpected mount %#v", mount)
			}
			if got := mount.IsReadOnly(); got != tt.want {
				t.Fatalf("IsReadOnly() = %v, want %v (other: %#v)", got, tt.want, mount.Other)
			}
		})
	}
}

// The merged config travels through the devcontainer.metadata label as JSON,
// so a read-only mount must stay read-only after a marshal/unmarshal round trip.
func TestMountJSONRoundTrip_KeepsReadOnly(t *testing.T) {
	var mount Mount
	if err := json.Unmarshal(
		[]byte(`{"source":"/a","target":"/b","type":"bind","readonly":true}`), &mount,
	); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	data, err := json.Marshal(&mount)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var roundTripped Mount
	if err := json.Unmarshal(data, &roundTripped); err != nil {
		t.Fatalf("unmarshal round trip: %v", err)
	}
	if !roundTripped.IsReadOnly() {
		t.Fatalf("read-only lost after round trip: %s", data)
	}
	if len(roundTripped.Other) != 1 {
		t.Fatalf("expected a single readonly option, got %#v", roundTripped.Other)
	}
}

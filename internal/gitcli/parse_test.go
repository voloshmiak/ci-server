package gitcli

import (
	"strings"
	"testing"
)

func TestParseHead(t *testing.T) {
	sha1 := strings.Repeat("a1", 20)
	sha256 := strings.Repeat("0f", 32)
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "sha1", in: sha1 + "\trefs/heads/main\n", want: sha1},
		{name: "sha256", in: sha256 + "\trefs/heads/main\n", want: sha256},
		{name: "warning first", in: "warning: something\n", wantErr: true},
		{name: "empty", in: "", wantErr: true},
		{name: "uppercase", in: strings.ToUpper(sha1) + "\trefs/heads/main", wantErr: true},
		{name: "short", in: "abc123\trefs/heads/main", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseHead(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseHead() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("parseHead() = %q, want %q", got, tt.want)
			}
		})
	}
}

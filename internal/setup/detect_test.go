package setup

import (
	"strings"
	"testing"
)

func TestSSHTunnel(t *testing.T) {
	for _, c := range []struct{ conn, who, want string }{
		{"203.0.113.7 51234 192.168.1.20 22", "sam", "ssh -L 8787:127.0.0.1:8787 sam@192.168.1.20"},
		{"203.0.113.7 51234 10.0.0.5 2222", "sam", "ssh -L 8787:127.0.0.1:8787 -p 2222 sam@10.0.0.5"},
		{"203.0.113.7 51234 10.0.0.5 22", "", "ssh -L 8787:127.0.0.1:8787 10.0.0.5"},
		{"", "sam", ""},
		{"garbage", "sam", ""},
	} {
		if got := sshTunnel(c.conn, c.who, "8787"); got != c.want {
			t.Errorf("sshTunnel(%q, %q) = %q, want %q", c.conn, c.who, got, c.want)
		}
	}
	// Only a loopback listener needs a tunnel.
	t.Setenv("SSH_CONNECTION", "203.0.113.7 51234 192.168.1.20 22")
	if got := SSHTunnel("0.0.0.0:8787"); got != "" {
		t.Errorf("SSHTunnel on 0.0.0.0 = %q, want none", got)
	}
	if got := SSHTunnel("127.0.0.1:9000"); !strings.HasPrefix(got, "ssh -L 9000:127.0.0.1:9000 ") {
		t.Errorf("SSHTunnel on 127.0.0.1:9000 = %q", got)
	}
}

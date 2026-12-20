package gateway

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Parallel()
	_, proxy, _ := net.ParseCIDR("172.30.0.0/24")
	proxies := []*net.IPNet{proxy}
	cases := []struct {
		name, remote, forwarded, want string
	}{
		{"прямой запрос: заголовок игнорируется", "203.0.113.7:5000", "198.51.100.1", "203.0.113.7"},
		{"от прокси: адрес клиента из X-Forwarded-For", "172.30.0.5:5000", "198.51.100.1", "198.51.100.1"},
		{"подделка слева не учитывается", "172.30.0.5:5000", "10.9.9.9, 198.51.100.1", "198.51.100.1"},
		{"цепочка доверенных прокси", "172.30.0.5:5000", "198.51.100.1, 172.30.0.9", "198.51.100.1"},
		{"от прокси без заголовка", "172.30.0.5:5000", "", "172.30.0.5"},
		{"мусор в заголовке", "172.30.0.5:5000", "not-an-ip", "172.30.0.5"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = c.remote
			if c.forwarded != "" {
				r.Header.Set("X-Forwarded-For", c.forwarded)
			}
			if got := clientIP(r, proxies); got != c.want {
				t.Fatalf("clientIP = %q, ожидается %q", got, c.want)
			}
		})
	}
}

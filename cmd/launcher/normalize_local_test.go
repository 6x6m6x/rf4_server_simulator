package main

import "testing"

func TestNormalizeLocal(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"", "127.0.0.1"},
		{"9500", "127.0.0.1:9500"},
		{":9500", "127.0.0.1:9500"},
		{"127.0.0.1:9500", "127.0.0.1:9500"},
		{"0.0.0.0:9500", "127.0.0.1:9500"}, // 远程启动脚本：监听通配，浏览器走回环
		{"[::]:9500", "127.0.0.1:9500"},
		{"[::1]:9500", "[::1]:9500"},
		{"192.168.1.10:9500", "192.168.1.10:9500"}, // 指定网卡 IP 原样
	}
	for _, c := range cases {
		if got := normalizeLocal(c.addr); got != c.want {
			t.Errorf("normalizeLocal(%q) = %q, want %q", c.addr, got, c.want)
		}
	}
}

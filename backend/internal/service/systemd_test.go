package service

import (
	"strings"
	"testing"
)

func TestNormalizeServiceName(t *testing.T) {
	ok := map[string]string{"": DefaultServiceName, "go-source": "go-source", "my_app.service": "my_app", " a@1 ": "a@1"}
	for in, want := range ok {
		got, err := NormalizeServiceName(in)
		if err != nil || got != want {
			t.Errorf("NormalizeServiceName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"../etc/passwd", "a b", "-x", "名字", "a;rm"} {
		if _, err := NormalizeServiceName(bad); err == nil {
			t.Errorf("NormalizeServiceName(%q) 应报错", bad)
		}
	}
}

func TestBuildUnit(t *testing.T) {
	u := buildUnit("go-source", "/www/app dir/go-source", "/www/app dir")
	for _, want := range []string{
		unitMarker,
		"WorkingDirectory=/www/app dir\n",
		`ExecStart="/www/app dir/go-source"`,
		"Restart=always",
		"RestartSec=5",
		"WantedBy=multi-user.target",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("unit 缺少 %q\n%s", want, u)
		}
	}
}

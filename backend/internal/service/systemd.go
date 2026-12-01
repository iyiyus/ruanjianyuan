package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// DefaultServiceName 默认 systemd 服务名
const DefaultServiceName = "go-source"

// unitMarker 标记由本程序生成的 unit，防止覆盖系统里已有的同名服务
const unitMarker = "# managed-by: go-source"

var serviceNameRegexp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}$`)

// unitDirs systemd 查找 unit 的常见目录
var unitDirs = []string{"/etc/systemd/system", "/run/systemd/system", "/lib/systemd/system", "/usr/lib/systemd/system"}

// SystemdStatus 服务注册状态
type SystemdStatus struct {
	Supported   bool   `json:"supported"`    // 当前系统支持 systemd
	Registered  bool   `json:"registered"`   // 已注册（unit 文件存在）
	Enabled     bool   `json:"enabled"`      // 已设置开机自启
	Active      string `json:"active"`       // systemctl is-active 结果
	UnderUnit   bool   `json:"under_unit"`   // 当前进程就是该服务拉起的
	ServiceName string `json:"service_name"` // 服务名
	ExePath     string `json:"exe_path"`
	WorkDir     string `json:"work_dir"`
	Message     string `json:"message,omitempty"`
}

// NormalizeServiceName 校验并规范服务名，空值返回默认名
func NormalizeServiceName(name string) (string, error) {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".service")
	if name == "" {
		return DefaultServiceName, nil
	}
	if !serviceNameRegexp.MatchString(name) {
		return "", errors.New("服务名只能包含字母、数字、下划线、点、@ 和中划线")
	}
	return name, nil
}

func unitPath(name string) string {
	return filepath.Join("/etc/systemd/system", name+".service")
}

// systemdSupported 是否为 Linux 且有 systemctl
func systemdSupported() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("当前系统为 %s，仅 Linux（systemd）支持注册服务", runtime.GOOS)
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("未找到 systemctl，当前系统不支持 systemd")
	}
	return nil
}

// programPaths 当前可执行文件与工作目录（程序依赖相对路径的 .env、dist、uploads，工作目录取当前目录）
func programPaths() (exe, workDir string, err error) {
	exe, err = os.Executable()
	if err != nil {
		return "", "", fmt.Errorf("获取程序路径失败: %w", err)
	}
	if real, e := filepath.EvalSymlinks(exe); e == nil {
		exe = real
	}
	exe, _ = filepath.Abs(exe)
	if strings.Contains(exe, string(filepath.Separator)+"go-build") {
		return "", "", errors.New("当前通过 go run 运行，请先编译为二进制再注册服务")
	}
	workDir, err = os.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("获取工作目录失败: %w", err)
	}
	return exe, workDir, nil
}

// ownedUnitConflict 同名服务已存在且不是本程序生成的则返回错误（防止顶替 cron、sshd、宝塔 nginx 等系统服务）
func ownedUnitConflict(name string) error {
	conflict := func(where string) error {
		return fmt.Errorf("系统中已存在同名服务 %s（%s），请换一个服务名", name, where)
	}
	for _, dir := range unitDirs {
		data, err := os.ReadFile(filepath.Join(dir, name+".service"))
		if err != nil {
			continue
		}
		if !strings.Contains(string(data), unitMarker) {
			return conflict(dir)
		}
	}
	// SysV 脚本（宝塔的 nginx/mysqld 等）会由 generator 生成同名 unit
	if _, err := os.Stat(filepath.Join("/etc/init.d", name)); err == nil {
		return conflict("/etc/init.d")
	}
	// 兜底：以 systemd 实际加载的定义为准
	out, err := exec.Command("systemctl", "show", "-p", "FragmentPath", "-p", "SourcePath", "--value", name+".service").Output()
	if err == nil {
		for _, p := range strings.Fields(string(out)) {
			if p != unitPath(name) {
				return conflict(p)
			}
		}
	}
	return nil
}

func quoteExec(p string) string {
	if strings.ContainsAny(p, " \t\"") {
		return `"` + strings.ReplaceAll(p, `"`, `\"`) + `"`
	}
	return p
}

// buildUnit 生成 unit 内容：开机自启 + 异常退出 5 秒后自动拉起
func buildUnit(name, exe, workDir string) string {
	return fmt.Sprintf(`%s
[Unit]
Description=iOS软件源管理系统 (%s)
After=network.target mysql.service mysqld.service mariadb.service

[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s
Restart=always
RestartSec=5
EnvironmentFile=-%s

[Install]
WantedBy=multi-user.target
`, unitMarker, name, workDir, quoteExec(exe), filepath.Join(workDir, ".env"))
}

// RegisterSystemd 写入 unit 文件，daemon-reload 并设置开机自启（不在此处启动，交给 HandoverToSystemd）
func RegisterSystemd(name string) (*SystemdStatus, error) {
	name, err := NormalizeServiceName(name)
	if err != nil {
		return nil, err
	}
	if err := systemdSupported(); err != nil {
		return nil, err
	}
	exe, workDir, err := programPaths()
	if err != nil {
		return nil, err
	}
	if err := ownedUnitConflict(name); err != nil {
		return nil, err
	}
	if err := os.WriteFile(unitPath(name), []byte(buildUnit(name, exe, workDir)), 0o644); err != nil {
		if os.IsPermission(err) {
			return nil, errors.New("写入服务文件失败：权限不足，请以 root 运行程序或手动执行 install-service.sh")
		}
		return nil, fmt.Errorf("写入服务文件失败: %w", err)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("daemon-reload 失败: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "enable", name).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("设置开机自启失败: %s", strings.TrimSpace(string(out)))
	}
	fmt.Printf("[systemd] 已注册服务 %s exe=%s workdir=%s\n", name, exe, workDir)
	return GetSystemdStatus(name), nil
}

// GetSystemdStatus 查询服务状态
func GetSystemdStatus(name string) *SystemdStatus {
	st := &SystemdStatus{ServiceName: name}
	n, err := NormalizeServiceName(name)
	if err != nil {
		st.Message = err.Error()
		return st
	}
	st.ServiceName = n
	st.ExePath, st.WorkDir, _ = programPaths()
	if err := systemdSupported(); err != nil {
		st.Message = err.Error()
		return st
	}
	st.Supported = true
	data, err := os.ReadFile(unitPath(n))
	st.Registered = err == nil && strings.Contains(string(data), unitMarker)
	if out, err := exec.Command("systemctl", "is-enabled", n).Output(); err == nil {
		st.Enabled = strings.TrimSpace(string(out)) == "enabled"
	}
	out, _ := exec.Command("systemctl", "is-active", n).Output()
	st.Active = strings.TrimSpace(string(out))
	st.UnderUnit = runningUnderUnit(n)
	return st
}

// IsSystemdRegistered 该服务是否已由本程序注册
func IsSystemdRegistered(name string) bool {
	n, err := NormalizeServiceName(name)
	if err != nil || systemdSupported() != nil {
		return false
	}
	data, err := os.ReadFile(unitPath(n))
	return err == nil && strings.Contains(string(data), unitMarker)
}

// runningUnderUnit 当前进程是否由该 systemd 服务拉起
func runningUnderUnit(name string) bool {
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "/"+name+".service")
}

// HandoverToSystemd 延迟后把进程交给 systemd 托管：
//   - 已由该服务拉起：直接退出，Restart=always 自动拉起（不调 systemctl restart，避免自己杀自己）
//   - 手动启动：先 systemctl start（新进程端口被占会按 RestartSec 重试），再退出当前进程让出端口
func HandoverToSystemd(name string, delay time.Duration) {
	go func() {
		time.Sleep(delay)
		if !runningUnderUnit(name) {
			if out, err := exec.Command("systemctl", "start", name).CombinedOutput(); err != nil {
				fmt.Printf("[systemd] 启动服务 %s 失败，保留当前进程: %v %s\n", name, err, strings.TrimSpace(string(out)))
				return
			}
		}
		fmt.Printf("[systemd] 当前进程退出，由 systemd 服务 %s 接管\n", name)
		os.Exit(0)
	}()
}

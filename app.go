package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const procScanner = `#!/bin/sh
action="${1:-list}"
signal="${2:-TERM}"
shift 2

[ "$#" -gt 0 ] || exit 0

# inode:port:uid for each listening socket in wanted ports
listeners="$(
  awk -v want=" $* " '
    function hex2dec(hex,    i, c, v, n) {
      n = 0
      hex = toupper(hex)
      for (i = 1; i <= length(hex); i++) {
        c = substr(hex, i, 1)
        v = index("0123456789ABCDEF", c) - 1
        if (v < 0) return -1
        n = (n * 16) + v
      }
      return n
    }
    NR > 1 && $4 == "0A" {
      split($2, local, ":")
      port = hex2dec(local[2])
      if (port > 0 && index(want, " " port " ") > 0) {
        print $10 ":" port ":" $8
      }
    }
  ' /proc/net/tcp /proc/net/tcp6 2>/dev/null || true
)"

[ -n "$listeners" ] || exit 0

# Best-effort inode -> "pid pid pid" map. Some fd readlinks fail when the
# owning process runs as a non-root user without CAP_SYS_PTRACE; those just
# stay unmapped and the listener still gets reported below.
inode_pids="$(
  for fd in /proc/[0-9]*/fd/*; do
    target="$(readlink "$fd" 2>/dev/null || true)"
    case "$target" in
      socket:\[*\]) ;;
      *) continue ;;
    esac
    inode="${target#socket:[}"
    inode="${inode%]}"
    pid="${fd#/proc/}"
    pid="${pid%%/*}"
    printf '%s %s\n' "$inode" "$pid"
  done | sort -u
)"

emitted=" "
killed=" "

for listener in $listeners; do
  inode="${listener%%:*}"
  rest="${listener#*:}"
  port="${rest%%:*}"
  uid="${rest##*:}"

  pids="$(printf '%s\n' "$inode_pids" | awk -v i="$inode" '$1==i {print $2}')"

  if [ -z "$pids" ]; then
    key="0:$port"
    case "$emitted" in
      *" $key "*) continue ;;
    esac
    emitted="$emitted$key "
    status="listening"
    if [ "$action" = "stop" ]; then
      status="pid-unknown"
    fi
    printf '%s\t%s\t%s\t%s\t%s\n' "0" "$port" "$status" "(pid unknown, uid=$uid)" ""
    continue
  fi

  for pid in $pids; do
    key="$pid:$port"
    case "$emitted" in
      *" $key "*) continue ;;
    esac
    emitted="$emitted$key "

    cmd="$(tr '\000' ' ' < "/proc/$pid/cmdline" 2>/dev/null || true)"
    [ -n "$cmd" ] || cmd="$(cat "/proc/$pid/comm" 2>/dev/null || true)"
    cwd="$(readlink "/proc/$pid/cwd" 2>/dev/null || true)"

    status="listening"
    if [ "$action" = "stop" ]; then
      case "$killed" in
        *" $pid "*) status="sent-$signal" ;;
        *)
          if kill "-$signal" "$pid" 2>/dev/null; then
            status="sent-$signal"
            killed="$killed$pid "
          else
            status="kill-failed"
          fi
          ;;
      esac
    fi

    printf '%s\t%s\t%s\t%s\t%s\n' "$pid" "$port" "$status" "$cmd" "$cwd"
  done
done
`

const defaultMonitorTargets = "host:3000,php83:8000-8010, php74:7000-7010"

type App struct {
	ctx        context.Context
	configPath string
	actionsMu  sync.Mutex
}

type ActionEntry struct {
	Time   string `json:"time"`
	Site   string `json:"site"`
	Action string `json:"action"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

const actionsMaxEntries = 500

type Site struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Container string `json:"container"`
	Port      int    `json:"port"`
	Directory string `json:"directory"`
	Command   string `json:"command"`
}

type ProcessInfo struct {
	PID      int    `json:"pid"`
	Status   string `json:"status"`
	Command  string `json:"command"`
	Cwd      string `json:"cwd"`
	DirMatch bool   `json:"dirMatch"`
}

type PortProcess struct {
	Container string `json:"container"`
	Port      int    `json:"port"`
	PID       int    `json:"pid"`
	Status    string `json:"status"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd"`
}

type SiteView struct {
	Site
	Running   bool          `json:"running"`
	Processes []ProcessInfo `json:"processes"`
	LastError string        `json:"lastError"`
}

type configFile struct {
	Sites []Site `json:"sites"`
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.configPath = defaultConfigPath()
}

func (a *App) ConfigPath() string {
	return a.configPath
}

func (a *App) DefaultMonitorTargets() string {
	return defaultMonitorTargets
}

func (a *App) ListSites() ([]SiteView, error) {
	sites, err := a.loadSites()
	if err != nil {
		return nil, err
	}
	return a.withStatuses(sites), nil
}

func (a *App) SaveSite(site Site) ([]SiteView, error) {
	site.Name = strings.TrimSpace(site.Name)
	site.Container = strings.TrimSpace(site.Container)
	site.Directory = strings.TrimSpace(site.Directory)
	site.Command = strings.TrimSpace(site.Command)

	if site.Name == "" {
		return nil, errors.New("站点名称不能为空")
	}
	if site.Container == "" {
		return nil, errors.New("容器不能为空")
	}
	if site.Port < 1 || site.Port > 65535 {
		return nil, errors.New("端口必须在 1-65535 之间")
	}
	if site.Directory == "" {
		return nil, errors.New("目录不能为空")
	}
	if site.Command == "" {
		return nil, errors.New("启动命令不能为空")
	}
	if site.ID == "" {
		site.ID = newID()
	}

	sites, err := a.loadSites()
	if err != nil {
		return nil, err
	}

	replaced := false
	for i := range sites {
		if sites[i].ID == site.ID {
			sites[i] = site
			replaced = true
			break
		}
	}
	if !replaced {
		sites = append(sites, site)
	}

	if err := a.saveSites(sites); err != nil {
		return nil, err
	}
	return a.withStatuses(sites), nil
}

func (a *App) DeleteSite(id string, stopFirst bool) ([]SiteView, error) {
	sites, err := a.loadSites()
	if err != nil {
		return nil, err
	}

	var deleted *Site
	next := make([]Site, 0, len(sites))
	for _, site := range sites {
		if site.ID == id {
			s := site
			deleted = &s
			if stopFirst {
				_, _ = a.stopSite(site)
			}
			continue
		}
		next = append(next, site)
	}

	if err := a.saveSites(next); err != nil {
		if deleted != nil {
			a.recordAction(*deleted, "delete", "error", err.Error())
		}
		return nil, err
	}
	if deleted != nil {
		detail := ""
		if stopFirst {
			detail = "stop-first"
		}
		a.recordAction(*deleted, "delete", "ok", detail)
	}
	return a.withStatuses(next), nil
}

func (a *App) StartSite(id string) ([]SiteView, error) {
	sites, site, err := a.findSite(id)
	if err != nil {
		return nil, err
	}
	if err := a.startSite(site); err != nil {
		a.recordAction(site, "start", "error", err.Error())
		return nil, err
	}
	a.recordAction(site, "start", "ok", "")
	time.Sleep(500 * time.Millisecond)
	return a.withStatuses(sites), nil
}

func (a *App) StopSite(id string) ([]SiteView, error) {
	sites, site, err := a.findSite(id)
	if err != nil {
		return nil, err
	}
	stopped, err := a.stopSite(site)
	if err != nil {
		a.recordAction(site, "stop", "error", err.Error())
		return nil, err
	}
	a.recordAction(site, "stop", "ok", stoppedDetail(stopped))
	time.Sleep(500 * time.Millisecond)
	return a.withStatuses(sites), nil
}

func (a *App) RestartSite(id string) ([]SiteView, error) {
	sites, site, err := a.findSite(id)
	if err != nil {
		return nil, err
	}
	stopped, err := a.stopSite(site)
	if err != nil {
		a.recordAction(site, "restart", "error", "stop: "+err.Error())
		return nil, err
	}
	time.Sleep(700 * time.Millisecond)
	if err := a.startSite(site); err != nil {
		a.recordAction(site, "restart", "error", "start: "+err.Error())
		return nil, err
	}
	a.recordAction(site, "restart", "ok", stoppedDetail(stopped))
	time.Sleep(500 * time.Millisecond)
	return a.withStatuses(sites), nil
}

func stoppedDetail(processes []ProcessInfo) string {
	var pids []string
	for _, p := range processes {
		if p.DirMatch && p.PID > 0 {
			pids = append(pids, strconv.Itoa(p.PID))
		}
	}
	if len(pids) == 0 {
		return "no matching process"
	}
	return "killed PID " + strings.Join(pids, ",")
}

func (a *App) OpenDirectory(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("目录为空")
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("目录不存在：%s", path)
		}
		return fmt.Errorf("目录不可访问：%s", err.Error())
	}
	_, stderr, err := runCommand("/usr/bin/open", path)
	if err != nil {
		return fmt.Errorf("打开失败：%s", firstNonEmpty(stderr, err.Error()))
	}
	return nil
}

func (a *App) OpenSite(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	wailsruntime.BrowserOpenURL(a.ctx, fmt.Sprintf("http://localhost:%d", port))
	return nil
}

func (a *App) PickDirectory(startDir string) (string, error) {
	startDir = strings.TrimSpace(startDir)
	if startDir != "" {
		if info, err := os.Stat(startDir); err != nil || !info.IsDir() {
			startDir = ""
		}
	}
	if startDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			startDir = home
		}
	}
	selected, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:                "选择项目目录",
		DefaultDirectory:     startDir,
		CanCreateDirectories: true,
	})
	if err != nil {
		return "", fmt.Errorf("打开目录选择器失败：%s", err.Error())
	}
	return selected, nil
}

func (a *App) ListPortProcesses(targetSpec string) ([]PortProcess, error) {
	targets, err := parseMonitorTargets(targetSpec)
	if err != nil {
		return nil, err
	}
	return a.scanPortTargets(targets, "list")
}

func (a *App) StopPortProcesses(targetSpec string) ([]PortProcess, error) {
	targets, err := parseMonitorTargets(targetSpec)
	if err != nil {
		return nil, err
	}
	processes, err := a.scanPortTargets(targets, "stop")
	if err != nil {
		return nil, err
	}
	time.Sleep(500 * time.Millisecond)
	return processes, nil
}

func (a *App) StopPortProcess(container string, port int) ([]PortProcess, error) {
	container = strings.TrimSpace(container)
	if container == "" {
		return nil, errors.New("容器不能为空")
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("端口必须在 1-65535 之间")
	}
	processes, err := a.scanPortTargets([]monitorTarget{{Name: container, Ports: []int{port}}}, "stop")
	if err != nil {
		return nil, err
	}
	time.Sleep(500 * time.Millisecond)
	return processes, nil
}

func (a *App) loadSites() ([]Site, error) {
	if a.configPath == "" {
		a.configPath = defaultConfigPath()
	}
	data, err := os.ReadFile(a.configPath)
	if errors.Is(err, os.ErrNotExist) {
		sites := []Site{
			{
				ID:        newID(),
				Name:      "GVA 8000",
				Container: "php83",
				Port:      8000,
				Directory: "/Users/huang/project/php/gva/server",
				Command:   "php artisan serve --host=0.0.0.0 --port={{port}}",
			},
		}
		return sites, a.saveSites(sites)
	}
	if err != nil {
		return nil, err
	}

	var cfg configFile
	if len(bytes.TrimSpace(data)) == 0 {
		return []Site{}, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return cfg.Sites, nil
}

func (a *App) saveSites(sites []Site) error {
	if a.configPath == "" {
		a.configPath = defaultConfigPath()
	}
	if err := os.MkdirAll(filepath.Dir(a.configPath), 0o755); err != nil {
		return err
	}
	sort.SliceStable(sites, func(i, j int) bool {
		if sites[i].Container == sites[j].Container {
			return sites[i].Port < sites[j].Port
		}
		return sites[i].Container < sites[j].Container
	})
	data, err := json.MarshalIndent(configFile{Sites: sites}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.configPath, data, 0o644)
}

func (a *App) findSite(id string) ([]Site, Site, error) {
	sites, err := a.loadSites()
	if err != nil {
		return nil, Site{}, err
	}
	for _, site := range sites {
		if site.ID == id {
			return sites, site, nil
		}
	}
	return nil, Site{}, errors.New("找不到站点")
}

func (a *App) withStatuses(sites []Site) []SiteView {
	views := make([]SiteView, 0, len(sites))
	for _, site := range sites {
		processes, err := a.scanSite(site, "list")
		running := false
		for i := range processes {
			if dirsEqual(processes[i].Cwd, site.Directory) {
				processes[i].DirMatch = true
				running = true
			}
		}
		view := SiteView{
			Site:      site,
			Running:   running,
			Processes: processes,
		}
		if err != nil {
			view.LastError = err.Error()
		}
		views = append(views, view)
	}
	return views
}

func (a *App) startSite(site Site) error {
	command := renderCommand(site.Command, site)
	logPath := siteLogPath(site.Port)
	wrapped := fmt.Sprintf("printf '\\n===== start %s =====\\n' \"$(date '+%%F %%T')\" >> %s 2>&1; exec %s >> %s 2>&1",
		shellEscape(site.Name), shellEscape(logPath), command, shellEscape(logPath))
	_, stderr, err := runDocker(
		"exec",
		"-d",
		"-w", site.Directory,
		site.Container,
		"sh",
		"-lc",
		wrapped,
	)
	if err != nil {
		return fmt.Errorf("启动失败：%s", firstNonEmpty(stderr, err.Error()))
	}
	return nil
}

func siteLogPath(port int) string {
	return fmt.Sprintf("/tmp/php-site-manager-%d.log", port)
}

func shellEscape(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func (a *App) stopSite(site Site) ([]ProcessInfo, error) {
	portProcesses, err := a.scanContainerPorts(site.Container, []int{site.Port}, "list")
	if err != nil {
		return nil, fmt.Errorf("扫描失败：%s", err.Error())
	}

	var pids []string
	results := make([]ProcessInfo, 0, len(portProcesses))
	for _, p := range portProcesses {
		match := dirsEqual(p.Cwd, site.Directory)
		info := ProcessInfo{
			PID:      p.PID,
			Status:   p.Status,
			Command:  p.Command,
			Cwd:      p.Cwd,
			DirMatch: match,
		}
		if match && p.PID > 0 {
			pids = append(pids, strconv.Itoa(p.PID))
			info.Status = "sent-TERM"
		}
		results = append(results, info)
	}

	if len(pids) > 0 {
		killCmd := "kill -TERM " + strings.Join(pids, " ")
		if _, stderr, err := runDocker("exec", "--privileged", site.Container, "sh", "-c", killCmd); err != nil {
			return nil, fmt.Errorf("kill 失败：%s", firstNonEmpty(stderr, err.Error()))
		}
	}
	return results, nil
}

func (a *App) scanSite(site Site, action string) ([]ProcessInfo, error) {
	portProcesses, err := a.scanContainerPorts(site.Container, []int{site.Port}, action)
	if err != nil {
		return nil, fmt.Errorf("扫描失败：%s", err.Error())
	}
	processes := make([]ProcessInfo, 0, len(portProcesses))
	for _, process := range portProcesses {
		processes = append(processes, ProcessInfo{
			PID:      process.PID,
			Status:   process.Status,
			Command:  process.Command,
			Cwd:      process.Cwd,
			DirMatch: dirsEqual(process.Cwd, site.Directory),
		})
	}
	return processes, nil
}

func (a *App) scanPortTargets(targets []monitorTarget, action string) ([]PortProcess, error) {
	var all []PortProcess
	for _, target := range targets {
		var processes []PortProcess
		var err error
		if isHostTarget(target.Name) {
			processes, err = a.scanHostPorts(target.Ports, action)
		} else {
			processes, err = a.scanContainerPorts(target.Name, target.Ports, action)
		}
		if err != nil {
			all = append(all, PortProcess{
				Container: target.Name,
				Status:    "scan-error",
				Command:   err.Error(),
			})
			continue
		}
		all = append(all, processes...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Container == all[j].Container {
			if all[i].Port == all[j].Port {
				return all[i].PID < all[j].PID
			}
			return all[i].Port < all[j].Port
		}
		return all[i].Container < all[j].Container
	})
	return all, nil
}

func (a *App) scanContainerPorts(container string, ports []int, action string) ([]PortProcess, error) {
	args := []string{
		"exec",
		"--privileged",
		"-i",
		container,
		"sh",
		"-s",
		"--",
		action,
		"TERM",
	}
	for _, port := range ports {
		args = append(args, strconv.Itoa(port))
	}
	stdout, stderr, err := runDockerWithInput(
		procScanner,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("扫描 %s:%v 失败：%s", container, ports, firstNonEmpty(stderr, err.Error()))
	}
	return parseProcScanner(stdout, container), nil
}

func (a *App) scanHostPorts(ports []int, action string) ([]PortProcess, error) {
	processes, err := listHostPorts(ports)
	if err != nil {
		return nil, err
	}
	if action == "stop" {
		killed := map[int]bool{}
		for i := range processes {
			if killed[processes[i].PID] {
				processes[i].Status = "sent-TERM"
				continue
			}
			if err := killHostPID(processes[i].PID); err != nil {
				processes[i].Status = "kill-failed"
				if processes[i].Command != "" {
					processes[i].Command += " | " + err.Error()
				} else {
					processes[i].Command = err.Error()
				}
			} else {
				processes[i].Status = "sent-TERM"
				killed[processes[i].PID] = true
			}
		}
	}
	return processes, nil
}

func listHostPorts(ports []int) ([]PortProcess, error) {
	stdout, stderr, err := runCommand(
		"/usr/sbin/lsof",
		"-nP",
		"-iTCP",
		"-sTCP:LISTEN",
		"-F", "pcn",
	)
	if err != nil {
		// lsof exits 1 when there is simply no match.
		if strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == "" {
			return []PortProcess{}, nil
		}
		return nil, fmt.Errorf("扫描 host:%v 失败：%s", ports, firstNonEmpty(stderr, err.Error()))
	}
	return parseLsof(stdout, ports), nil
}

func parseLsof(output string, ports []int) []PortProcess {
	var result []PortProcess
	var pid int
	var command string
	var listenPorts []int
	wanted := map[int]bool{}
	for _, port := range ports {
		wanted[port] = true
	}
	seen := map[string]bool{}

	flush := func() {
		if pid <= 0 {
			return
		}
		for _, port := range listenPorts {
			if !wanted[port] {
				continue
			}
			key := strconv.Itoa(pid) + ":" + strconv.Itoa(port)
			if seen[key] {
				continue
			}
			seen[key] = true
			result = append(result, PortProcess{
				Container: "host",
				Port:      port,
				PID:       pid,
				Status:    "listening",
				Command:   command,
			})
		}
	}

	for _, line := range strings.Split(output, "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			flush()
			pid, _ = strconv.Atoi(strings.TrimSpace(line[1:]))
			command = ""
			listenPorts = nil
		case 'c':
			command = strings.TrimSpace(line[1:])
		case 'n':
			name := strings.TrimSpace(line[1:])
			if port, ok := lsofNamePort(name); ok {
				listenPorts = append(listenPorts, port)
			}
			if name != "" && command != "" {
				command += " " + name
			} else if name != "" {
				command = name
			}
		}
	}
	flush()

	sort.SliceStable(result, func(i, j int) bool {
		return result[i].PID < result[j].PID
	})
	return result
}

func lsofNamePort(name string) (int, bool) {
	if idx := strings.IndexByte(name, ' '); idx >= 0 {
		name = name[:idx]
	}
	idx := strings.LastIndex(name, ":")
	if idx < 0 || idx == len(name)-1 {
		return 0, false
	}
	port, err := strconv.Atoi(name[idx+1:])
	if err != nil {
		return 0, false
	}
	return port, true
}

func killHostPID(pid int) error {
	if pid <= 0 {
		return errors.New("PID 无效")
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Signal(syscall.SIGTERM)
}

type monitorTarget struct {
	Name  string
	Ports []int
}

func parseMonitorTargets(spec string) ([]monitorTarget, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		spec = defaultMonitorTargets
	}
	parts := splitMonitorTargetSpec(spec)
	targets := make([]monitorTarget, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, portSpec, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("目标格式应为 container:ports，当前是 %q", part)
		}
		name = normalizeTargetName(name)
		if name == "" {
			return nil, fmt.Errorf("目标缺少容器名：%q", part)
		}
		ports, err := parsePortSpec(portSpec)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		targets = append(targets, monitorTarget{Name: name, Ports: ports})
	}
	if len(targets) == 0 {
		return nil, errors.New("请至少填写一个监控目标")
	}
	return targets, nil
}

func splitMonitorTargetSpec(spec string) []string {
	rawParts := strings.Split(spec, ",")
	var parts []string
	current := ""
	for _, raw := range rawParts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if strings.Contains(part, ":") {
			if current != "" {
				parts = append(parts, current)
			}
			current = part
		} else if current != "" {
			current += "," + part
		} else {
			parts = append(parts, part)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

func normalizeTargetName(name string) string {
	name = strings.TrimSpace(name)
	switch strings.ToLower(name) {
	case "mac", "local", "localhost", "127.0.0.1":
		return "host"
	default:
		return name
	}
}

func isHostTarget(name string) bool {
	return normalizeTargetName(name) == "host"
}

func parsePortSpec(spec string) ([]int, error) {
	var ports []int
	seen := map[int]bool{}
	for _, commaPart := range strings.Split(spec, ",") {
		for _, part := range strings.Split(commaPart, "|") {
			for _, subpart := range strings.Split(part, " ") {
				for _, item := range strings.Split(subpart, ";") {
					for _, raw := range strings.Split(item, "/") {
						raw = strings.TrimSpace(raw)
						if raw == "" {
							continue
						}
						if strings.Contains(raw, "-") {
							startText, endText, _ := strings.Cut(raw, "-")
							start, err := strconv.Atoi(strings.TrimSpace(startText))
							if err != nil {
								return nil, fmt.Errorf("端口范围无效：%q", raw)
							}
							end, err := strconv.Atoi(strings.TrimSpace(endText))
							if err != nil {
								return nil, fmt.Errorf("端口范围无效：%q", raw)
							}
							if start > end {
								return nil, fmt.Errorf("端口范围无效：%q", raw)
							}
							for port := start; port <= end; port++ {
								if err := addPort(&ports, seen, port); err != nil {
									return nil, err
								}
							}
						} else {
							port, err := strconv.Atoi(raw)
							if err != nil {
								return nil, fmt.Errorf("端口无效：%q", raw)
							}
							if err := addPort(&ports, seen, port); err != nil {
								return nil, err
							}
						}
					}
				}
			}
		}
	}
	if len(ports) == 0 {
		return nil, errors.New("端口不能为空")
	}
	sort.Ints(ports)
	return ports, nil
}

func addPort(ports *[]int, seen map[int]bool, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口必须在 1-65535 之间：%d", port)
	}
	if !seen[port] {
		*ports = append(*ports, port)
		seen[port] = true
	}
	return nil
}

func parseProcScanner(text string, container string) []PortProcess {
	var processes []PortProcess
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 5)
		if len(parts) < 4 {
			continue
		}
		pid, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		cwd := ""
		if len(parts) == 5 {
			cwd = strings.TrimSpace(parts[4])
		}
		processes = append(processes, PortProcess{
			Container: container,
			Port:      port,
			PID:       pid,
			Status:    parts[2],
			Command:   strings.TrimSpace(parts[3]),
			Cwd:       cwd,
		})
	}
	return processes
}

func normalizeDir(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	return p
}

func dirsEqual(a, b string) bool {
	a = normalizeDir(a)
	b = normalizeDir(b)
	return a != "" && a == b
}

func parseProcesses(text string) []ProcessInfo {
	var processes []ProcessInfo
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		pid, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		processes = append(processes, ProcessInfo{
			PID:     pid,
			Status:  parts[1],
			Command: strings.TrimSpace(parts[2]),
		})
	}
	return processes
}

func renderCommand(command string, site Site) string {
	replacer := strings.NewReplacer(
		"{{port}}", strconv.Itoa(site.Port),
		"{{dir}}", site.Directory,
		"{{container}}", site.Container,
	)
	return replacer.Replace(command)
}

func runDocker(args ...string) (string, string, error) {
	return runDockerWithInput("", args...)
}

func runDockerWithInput(input string, args ...string) (string, string, error) {
	return runCommandWithInput(input, dockerBin(), args...)
}

func runCommand(name string, args ...string) (string, string, error) {
	return runCommandWithInput("", name, args...)
}

func runCommandWithInput(input string, name string, args ...string) (string, string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "PATH=/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin")
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), strings.TrimSpace(stderr.String()), err
}

func dockerBin() string {
	if configured := strings.TrimSpace(os.Getenv("DOCKER_BIN")); configured != "" {
		return configured
	}
	for _, path := range []string{"/usr/local/bin/docker", "/opt/homebrew/bin/docker"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "docker"
}

func (a *App) actionsLogPath() string {
	if a.configPath == "" {
		a.configPath = defaultConfigPath()
	}
	return filepath.Join(filepath.Dir(a.configPath), "actions.log")
}

func (a *App) recordAction(site Site, action, status, detail string) {
	entry := ActionEntry{
		Time:   time.Now().Format(time.RFC3339),
		Site:   fmt.Sprintf("%s (%s:%d)", site.Name, site.Container, site.Port),
		Action: action,
		Status: status,
		Detail: detail,
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}

	a.actionsMu.Lock()
	defer a.actionsMu.Unlock()

	path := a.actionsLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

func (a *App) ListActions(limit int) ([]ActionEntry, error) {
	if limit <= 0 {
		limit = 200
	}
	a.actionsMu.Lock()
	defer a.actionsMu.Unlock()

	path := a.actionsLogPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []ActionEntry{}, nil
	}
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > actionsMaxEntries {
		// trim file in place so it stays bounded
		trimmed := strings.Join(lines[len(lines)-actionsMaxEntries:], "\n") + "\n"
		_ = os.WriteFile(path, []byte(trimmed), 0o644)
		lines = lines[len(lines)-actionsMaxEntries:]
	}

	start := 0
	if len(lines) > limit {
		start = len(lines) - limit
	}
	entries := make([]ActionEntry, 0, len(lines)-start)
	for i := len(lines) - 1; i >= start; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var entry ActionEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (a *App) ClearActions() error {
	a.actionsMu.Lock()
	defer a.actionsMu.Unlock()
	path := a.actionsLogPath()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (a *App) TailSiteLog(id string, lines int) (string, error) {
	if lines <= 0 {
		lines = 300
	}
	_, site, err := a.findSite(id)
	if err != nil {
		return "", err
	}
	logPath := siteLogPath(site.Port)
	cmd := fmt.Sprintf("[ -f %s ] && tail -n %d %s || echo '(暂无日志，启动一次站点后会自动写入)'",
		shellEscape(logPath), lines, shellEscape(logPath))
	stdout, stderr, err := runDocker("exec", site.Container, "sh", "-c", cmd)
	if err != nil {
		return "", fmt.Errorf("读取日志失败：%s", firstNonEmpty(stderr, err.Error()))
	}
	return stdout, nil
}

func (a *App) ClearSiteLog(id string) error {
	_, site, err := a.findSite(id)
	if err != nil {
		return err
	}
	logPath := siteLogPath(site.Port)
	cmd := fmt.Sprintf(": > %s", shellEscape(logPath))
	_, stderr, err := runDocker("exec", site.Container, "sh", "-c", cmd)
	if err != nil {
		return fmt.Errorf("清空失败：%s", firstNonEmpty(stderr, err.Error()))
	}
	return nil
}

func defaultConfigPath() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "php-site-manager", "sites.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".php-site-manager", "sites.json")
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return "未知错误"
}

// The Mainframe's screen. Replaces getty on tty1 and shows, in a kit-style
// window, the name, address and health of this Mainframe and, until it is
// claimed, the setup link as a QR code for the Terminal app. Any key opens a
// normal login. Standard library only; the QR code comes from qrencode.
//
// Run as root it also writes what it shows to /run/quotient-os/screen.json,
// which the screen kiosk reads (the kiosk user cannot ask for the setup code).
// --no-login is the kiosk's fallback when the graphical screen cannot start:
// the same window, and keys do nothing. It runs as the kiosk user, so it takes
// the setup link from that file.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	reset   = "\033[0m"
	bold    = "\033[1m"
	dim     = "\033[2m"
	green   = "\033[32m"
	ink     = "\033[30m"
	onGreen = "\033[42m"
	width   = 74
)

const screenState = "/run/quotient-os/screen.json"

var noLogin bool

func main() {
	noLogin = len(os.Args) > 1 && os.Args[1] == "--no-login"
	stty("raw", "-echo")
	defer stty("sane")
	keys := make(chan struct{}, 1)
	go func() {
		r := bufio.NewReader(os.Stdin)
		for {
			if _, err := r.ReadByte(); err != nil {
				time.Sleep(time.Second)
				continue
			}
			keys <- struct{}{}
		}
	}()
	for {
		fmt.Print(strings.ReplaceAll(render(collect()), "\n", "\r\n"))
		select {
		case <-keys:
			if noLogin {
				continue
			}
			stty("sane")
			fmt.Print("\033[2J\033[H")
			if err := syscall.Exec("/bin/login", []string{"login"}, os.Environ()); err != nil {
				fmt.Fprintln(os.Stderr, "login:", err)
				os.Exit(1)
			}
		case <-time.After(15 * time.Second):
		}
	}
}

func stty(args ...string) {
	c := exec.Command("stty", args...)
	c.Stdin = os.Stdin
	_ = c.Run()
}

type state struct {
	name, version, health string
	addrs                 []string
	firstBoot, configured bool
	httpPort              int
	claim
}

// claim is what the root console knows about the Claim and passes on in
// screen.json. Both fields are empty while the answer isn't known.
type claim struct {
	Link    string `json:"link"`
	Claimed bool   `json:"claimed"`
}

func collect() state {
	s := state{}
	s.name, _ = os.Hostname()
	if b, err := os.ReadFile("/etc/quotient-os-release"); err == nil {
		s.version = strings.TrimSpace(string(b))
	}
	_, e1 := os.Stat("/var/lib/quotient-os/.firstboot-done")
	s.firstBoot = e1 == nil
	_, e2 := os.Stat("/var/lib/quotient/.configured")
	s.configured = e2 == nil
	if out, err := exec.Command("ip", "-4", "-o", "addr", "show", "scope", "global").Output(); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f := strings.Fields(line)
			// Pod networking (Calico's vxlan, cali*, cni*) is not an address anyone can reach.
			if len(f) >= 4 && !strings.HasPrefix(f[1], "vxlan") && !strings.HasPrefix(f[1], "cali") && !strings.HasPrefix(f[1], "cni") && !strings.HasPrefix(f[1], "flannel") {
				s.addrs = append(s.addrs, strings.Split(f[3], "/")[0]+"  ("+f[1]+")")
			}
		}
	}
	s.httpPort = httpPort()
	switch {
	case !s.firstBoot:
		s.health = "first boot: installing the Mainframe software"
	case !s.configured:
		s.health = "setting up (this takes a few minutes)"
	default:
		s.health = "starting"
		client := http.Client{Timeout: 2 * time.Second}
		if resp, err := client.Get(fmt.Sprintf("http://localhost:%d/api/health", s.httpPort)); err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				s.health = "healthy"
			}
		}
	}
	if os.Geteuid() != 0 {
		if b, err := os.ReadFile(screenState); err == nil {
			_ = json.Unmarshal(b, &s.claim)
		}
		return s
	}
	if s.configured {
		if out, err := exec.Command("quotient", "setup-code", "--json").Output(); err == nil {
			s.claim = parseSetupCode(out)
		}
	}
	writeScreenState(s)
	return s
}

// parseSetupCode reads `quotient setup-code --json`.
func parseSetupCode(out []byte) claim {
	var info struct {
		Claimed     bool   `json:"claimed"`
		SetupLink   string `json:"setup_link"`
		SetupLinkIP string `json:"setup_link_ip"`
	}
	_ = json.Unmarshal(out, &info)
	if info.SetupLink == "" {
		info.SetupLink = info.SetupLinkIP
	}
	return claim{Link: info.SetupLink, Claimed: info.Claimed}
}

// httpPort is the web port chosen with `quotient configure --set http_port=`.
func httpPort() int {
	b, _ := os.ReadFile("/var/lib/quotient/http-port")
	if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
		return n
	}
	return 80
}

// writeScreenState hands the kiosk what this console shows.
func writeScreenState(s state) {
	b, _ := json.Marshal(map[string]any{
		"name": s.name, "version": s.version, "health": s.health,
		"healthy": s.health == "healthy", "link": s.Link, "claimed": s.Claimed,
		"addresses": s.addrs, "http_port": s.httpPort,
	})
	tmp := screenState + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return
	}
	// Readable by the kiosk user's group only: it carries the setup code.
	if g, err := user.LookupGroup("quotient-kiosk"); err == nil {
		gid, _ := strconv.Atoi(g.Gid)
		_ = os.Chown(tmp, 0, gid)
	}
	_ = os.Rename(tmp, screenState)
}

func render(s state) string {
	var b strings.Builder
	b.WriteString("\033[2J\033[H\n")
	// Title bar: green with an ink label, like the kit's window title bar.
	title := " QUOTIENT MAINFRAME · " + strings.ToUpper(s.name) + " "
	b.WriteString("  " + onGreen + ink + bold + fmt.Sprintf("%-*s", width, title) + reset + "\n")
	b.WriteString("  " + strings.Repeat("─", width) + "\n")
	row := func(label, value string) {
		b.WriteString(fmt.Sprintf("  %s%-10s%s %s\n", dim, label, reset, value))
	}
	if len(s.addrs) == 0 {
		row("Address", dim+"waiting for the network"+reset)
	} else {
		row("Address", s.addrs[0])
		for _, a := range s.addrs[1:] {
			row("", a)
		}
	}
	dot := dim + "○" + reset
	if s.health == "healthy" {
		dot = green + "●" + reset
	}
	row("Status", dot+" "+s.health)
	b.WriteString("\n")
	switch {
	case s.Link != "":
		b.WriteString("  " + bold + "Not claimed yet." + reset + " Open the Terminal app on your phone and scan this code,\n")
		b.WriteString("  or open the link on a computer on the same network:\n\n")
		b.WriteString("  " + green + s.Link + reset + "\n\n")
		if out, err := exec.Command("qrencode", "-t", "ANSIUTF8", "-m", "1", s.Link).Output(); err == nil {
			for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
				b.WriteString("    " + line + "\n")
			}
		}
	case s.Claimed && s.health == "healthy":
		b.WriteString("  This Mainframe is claimed. Open the Terminal app on your phone to use it.\n")
	case s.Claimed:
		b.WriteString("  This Mainframe is claimed. Wait until its status is healthy, then open the\n")
		b.WriteString("  Terminal app on your phone to use it.\n")
	default:
		b.WriteString("  If this Mainframe isn't claimed yet, its setup code appears here when it's ready.\n")
	}
	hint := " · press any key to sign in"
	if noLogin {
		hint = " · the console on Ctrl+Alt+F1 has a login"
	}
	b.WriteString("\n  " + dim + s.version + hint + reset + "\n")
	return b.String()
}

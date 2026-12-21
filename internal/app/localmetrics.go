package app

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
	"github.com/zk3151463/sparkterm/internal/icons"
	"github.com/zk3151463/sparkterm/internal/session"
	"github.com/zk3151463/sparkterm/internal/theme"
	"github.com/zk3151463/sparkterm/locales"
)

// The local machine's version of the monitor and process panels. The
// remote panels read /proc over SSH; here the same shapes are filled from
// the operating system's own counters, so the right rail works on a
// terminal that only has a local shell.

// localMetricEvery is the interval of the local monitor's readings.
const localMetricEvery = 2 * time.Second

// localMetricState holds the previous counters, needed for rates, and
// the last reading the panels show. It is used on the UI thread only.
type localMetricState struct {
	cpuAt    time.Time
	cpuTotal float64
	cpuIdle  float64
	cores    map[string][2]float64 // total and idle, by core ID
	netAt    time.Time
	net      map[string]net.IOCountersStat
	reading  session.Reading
}

// localMetrics returns the latest reading of this computer and asks for
// another frame when the next one is due. Only one timer is pending: a
// new one is set when a reading is taken.
func (a *App) localMetrics(c *ui.Context) session.Reading {
	if a.localMetric == nil {
		a.localMetric = &localMetricState{cores: map[string][2]float64{}, net: map[string]net.IOCountersStat{}}
	}
	st := a.localMetric
	now := time.Now()
	if st.cpuAt.IsZero() || now.Sub(st.cpuAt) >= localMetricEvery {
		st.read(now)
		c.After(localMetricEvery)
	}
	return st.reading
}

// resetLocalMetrics drops the rates so the next frame reads again.
func (a *App) resetLocalMetrics() {
	a.localMetric = nil
}

// localMonitorPanel is the system monitor's body on a local terminal:
// the same cards the SSH panel shows, filled from this computer.
func (a *App) localMonitorPanel(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	fam := a.termFamily()
	rd := a.localMetrics(c)
	name := "localhost"
	if hi, err := host.Info(); err == nil && hi != nil && hi.Hostname != "" {
		name = hi.Hostname
	}
	a.panelCard(c, tok, "syslocal", icons.LocalShell, tok.Accent, m.SysSection(), "", func() {
		kv := []string{m.FieldHost(), name, m.SysOS(), rd.OSName, m.SysAddress(), "127.0.0.1"}
		if rd.Kernel != "" {
			kv = append(kv, m.SysKernel(), rd.Kernel)
		}
		facts(c, tok, fam, kv...)
	})
	a.cpuCard(c, m, tok, fam, rd)
	a.memCard(c, m, tok, fam, rd)
	a.netCard(c, m, tok, fam, rd)
	a.diskCard(c, m, tok, fam, rd)
	if pill(c, m.Refresh(), false, false, false) {
		a.resetLocalMetrics()
		c.Invalidate()
	}
}

// cpuTimesTotal is every kind of time a CPU accounted for, in seconds.
func cpuTimesTotal(t cpu.TimesStat) float64 {
	return t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal + t.Guest + t.GuestNice
}

// cpuTimesIdle is the time a CPU did nothing, in seconds.
func cpuTimesIdle(t cpu.TimesStat) float64 { return t.Idle + t.Iowait }

// busyPercent is the busy share between two readings of one counter.
func busyPercent(total, idle, pTotal, pIdle float64) (float64, bool) {
	d := total - pTotal
	if d <= 0 || pTotal <= 0 {
		return 0, false
	}
	busy := d - (idle - pIdle)
	if busy < 0 {
		busy = 0
	}
	return min(busy/d*100, 100), true
}

// read takes one reading of this computer. The first reading only seeds
// the counters: CPU and network rates need two.
func (st *localMetricState) read(now time.Time) {
	rd := session.Reading{OS: runtime.GOOS}
	if hi, err := host.Info(); err == nil && hi != nil {
		rd.OSName = strings.TrimSpace(hi.Platform + " " + hi.PlatformVersion)
		rd.Kernel = hi.KernelVersion
		if rd.OSName == "" {
			rd.OSName = hi.OS
		}
	}

	if all, err := cpu.Times(false); err == nil && len(all) > 0 {
		total, idle := cpuTimesTotal(all[0]), cpuTimesIdle(all[0])
		if st.cpuAt.IsZero() {
			rd.CPUOK = false
		} else if pct, ok := busyPercent(total, idle, st.cpuTotal, st.cpuIdle); ok {
			rd.CPU, rd.CPUOK = pct, true
		}
		st.cpuTotal, st.cpuIdle = total, idle
	}
	if per, err := cpu.Times(true); err == nil {
		rd.CPUCount = len(per)
		cores := make([]session.Core, 0, len(per))
		for _, t := range per {
			total, idle := cpuTimesTotal(t), cpuTimesIdle(t)
			pct, ok := busyPercent(total, idle, st.cores[t.CPU][0], st.cores[t.CPU][1])
			cores = append(cores, session.Core{Pct: pct, OK: ok && st.cores[t.CPU][0] > 0})
			st.cores[t.CPU] = [2]float64{total, idle}
		}
		rd.Cores = cores
	}

	if v, err := mem.VirtualMemory(); err == nil && v != nil {
		rd.MemUsedKB, rd.MemTotalKB = v.Used/1024, v.Total/1024
		rd.MemPct, rd.MemOK = v.UsedPercent, v.Total > 0
	}
	if s, err := mem.SwapMemory(); err == nil && s != nil {
		rd.SwapUsedKB, rd.SwapTotalKB = s.Used/1024, s.Total/1024
		rd.SwapPct, rd.SwapOK = s.UsedPercent, s.Total > 0
	}

	if parts, err := disk.Partitions(false); err == nil {
		for _, p := range parts {
			u, err := disk.Usage(p.Mountpoint)
			if err != nil || u == nil || u.Total == 0 {
				continue
			}
			rd.Vols = append(rd.Vols, session.VolUse{
				Mount: p.Mountpoint, TotalKB: u.Total / 1024, UsedKB: u.Used / 1024, Pct: u.UsedPercent,
			})
		}
	}

	if avg, err := load.Avg(); err == nil && avg != nil {
		rd.Load1, rd.Load5, rd.Load15, rd.LoadOK = avg.Load1, avg.Load5, avg.Load15, true
	}

	if counters, err := net.IOCounters(true); err == nil {
		secs := now.Sub(st.netAt).Seconds()
		for _, c := range counters {
			if c.Name == "" || strings.EqualFold(c.Name, "lo") || strings.Contains(strings.ToLower(c.Name), "loopback") {
				continue
			}
			n := session.NICRate{Name: c.Name}
			if prev, ok := st.net[c.Name]; ok && secs > 0 {
				up := float64(c.BytesSent) - float64(prev.BytesSent)
				down := float64(c.BytesRecv) - float64(prev.BytesRecv)
				if up < 0 {
					up = 0
				}
				if down < 0 {
					down = 0
				}
				n.Up, n.Down, n.OK = up/secs, down/secs, true
				rd.NetUp += n.Up
				rd.NetDown += n.Down
			}
			rd.NICs = append(rd.NICs, n)
			st.net[c.Name] = c
		}
		rd.NetOK = !st.netAt.IsZero() && secs > 0
	}

	st.cpuAt, st.netAt = now, now
	st.reading = rd
}

// localProcSample reads this computer's processes once, in the shape the
// existing ProcDelta uses for the remote /proc reading. CPU times are
// hundredths of a second, RSS and total memory are KiB.
func (a *App) localProcSample(ctx context.Context) (session.ProcSample, error) {
	all, err := cpu.TimesWithContext(ctx, false)
	if err != nil || len(all) == 0 {
		return session.ProcSample{}, err
	}
	var total float64
	for _, t := range all {
		total += cpuTimesTotal(t)
	}
	count := len(all)
	if per, err := cpu.TimesWithContext(ctx, true); err == nil && len(per) > 0 {
		count = len(per)
	}
	var memKB uint64
	if v, err := mem.VirtualMemoryWithContext(ctx); err == nil && v != nil {
		memKB = v.Total / 1024
	}
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return session.ProcSample{}, err
	}
	s := session.ProcSample{
		At: time.Now(), CPUTotal: uint64(total * 100), CPUs: max(count, 1),
		PageKB: 1, MemKB: memKB, Users: map[string]string{}, Procs: map[int]session.ProcRaw{},
	}
	for _, p := range procs {
		pid := int(p.Pid)
		name, _ := p.NameWithContext(ctx)
		if name == "" {
			name = strconv.Itoa(pid)
		}
		user, _ := p.UsernameWithContext(ctx)
		if user == "" {
			user = "-"
		}
		s.Users[user] = user
		raw := session.ProcRaw{PID: pid, Name: name, UID: user}
		if times, err := p.TimesWithContext(ctx); err == nil && times != nil {
			raw.Ticks = uint64((times.User + times.System) * 100)
		}
		if mi, err := p.MemoryInfoWithContext(ctx); err == nil && mi != nil {
			raw.RSS = mi.RSS / 1024
		}
		if io, err := p.IOCountersWithContext(ctx); err == nil && io != nil {
			raw.Read, raw.Write, raw.IOOK = io.ReadBytes, io.WriteBytes, true
		}
		s.Procs[pid] = raw
	}
	return s, nil
}

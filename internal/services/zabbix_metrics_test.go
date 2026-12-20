package services

import (
	"testing"

	"go-hephaestus/internal/core/domain"
)

func TestApplyZabbixItemValues(t *testing.T) {
	inst := &domain.MonitoringInstance{ID: "mi-1", Name: "srv-1"}
	items := []ZabbixItemValue{
		{HostID: "h1", ItemID: "1", Key: "system.cpu.util", Units: "%", LastValue: "42.5"},
		{HostID: "h1", ItemID: "2", Key: "system.cpu.num", LastValue: "8"},
		{HostID: "h1", ItemID: "3", Key: "system.cpu.load[all,avg1]", LastValue: "0.75"},
		{HostID: "h1", ItemID: "4", Key: "vm.memory.size[total]", Units: "B", LastValue: "8589934592"},
		{HostID: "h1", ItemID: "5", Key: "vm.memory.size[available]", Units: "B", LastValue: "2147483648"},
		{HostID: "h1", ItemID: "6", Key: "vfs.fs.size[/,pused]", Units: "%", LastValue: "55.5"},
		{HostID: "h1", ItemID: "7", Key: "net.if.in[eth0]", Units: "bps", LastValue: "8388608"},
		{HostID: "h1", ItemID: "8", Key: "net.if.out[eth0]", Units: "bps", LastValue: "4194304"},
		{HostID: "h1", ItemID: "9", Key: "system.uptime", Units: "uptime", LastValue: "3661"},
		{HostID: "h1", ItemID: "10", Key: "system.cpu.util[,idle]", Units: "%", LastValue: "10"},
		{HostID: "other", ItemID: "11", Key: "system.cpu.util", Units: "%", LastValue: "99"},
	}

	m := applyZabbixItemValues(inst, "h1", items)
	if m == nil || !m.IsOnline {
		t.Fatal("expected online metrics")
	}
	if m.CPUPct == nil || *m.CPUPct != 42.5 {
		t.Fatalf("unexpected cpu pct: %v", m.CPUPct)
	}
	if m.MemPct == nil || *m.MemPct != 75 {
		t.Fatalf("expected 75%% memory, got %v", m.MemPct)
	}
	if m.DiskPct == nil || *m.DiskPct != 55.5 {
		t.Fatalf("unexpected disk pct: %v", m.DiskPct)
	}
	if len(m.Disks) != 1 || m.Disks[0].Mountpoint != "/" || m.Disks[0].UsagePct != 55.5 {
		t.Fatalf("unexpected mounted disks: %+v", m.Disks)
	}
	if m.CPUCount != 8 || m.CPULoad1m == nil || *m.CPULoad1m != 0.75 {
		t.Fatalf("unexpected cpu info: cores=%d load=%v", m.CPUCount, m.CPULoad1m)
	}
	if m.NetDownloadMB != 1 || m.NetUploadMB != 0.5 {
		t.Fatalf("unexpected network MB/s: in=%v out=%v", m.NetDownloadMB, m.NetUploadMB)
	}
	if m.UptimeHuman != "1h 1m" {
		t.Fatalf("unexpected uptime: %q", m.UptimeHuman)
	}

	fallback := applyZabbixItemValues(inst, "h1", []ZabbixItemValue{
		{HostID: "h1", Key: "system.cpu.util[,idle]", Units: "%", LastValue: "10"},
	})
	if fallback.CPUPct == nil || *fallback.CPUPct != 90 {
		t.Fatalf("expected idle-derived 90%% cpu, got %v", fallback.CPUPct)
	}
}

func TestSelectZabbixHistoryItems(t *testing.T) {
	items := []domain.ZabbixItem{
		{ID: "1", Key: "system.cpu.util[,idle]"},
		{ID: "2", Key: "system.cpu.util"},
		{ID: "3", Key: "vm.memory.utilization"},
		{ID: "4", Key: "vfs.fs.size[/,pused]"},
		{ID: "5", Key: "net.if.in[lo]"},
		{ID: "6", Key: "net.if.in[eth0]"},
		{ID: "7", Key: "net.if.out[eth0]"},
	}
	cpu, mem, disk, netIn, netOut, cpuIdle := selectZabbixHistoryItems(items)
	if cpu == nil || cpu.ID != "2" || cpuIdle {
		t.Fatalf("expected non-idle cpu item, got %+v idle=%v", cpu, cpuIdle)
	}
	if mem == nil || mem.ID != "3" || disk == nil || disk.ID != "4" {
		t.Fatalf("unexpected mem/disk selection: %+v %+v", mem, disk)
	}
	if netIn == nil || netIn.ID != "6" || netOut == nil || netOut.ID != "7" {
		t.Fatalf("unexpected net selection: %+v %+v", netIn, netOut)
	}
	idleCPU, _, _, _, _, idle := selectZabbixHistoryItems([]domain.ZabbixItem{{ID: "9", Key: "system.cpu.util[,idle]"}})
	if idleCPU == nil || idleCPU.ID != "9" || !idle {
		t.Fatalf("expected idle cpu fallback, got %+v idle=%v", idleCPU, idle)
	}
}

func TestMatchZabbixHost(t *testing.T) {
	hosts := []domain.ZabbixHost{
		{ID: "h1", Host: "srv-1", Name: "Server One", IP: "10.20.3.10"},
	}
	if h := matchZabbixHost(hosts, "10.20.3.10", "", ""); h == nil || h.ID != "h1" {
		t.Fatal("expected match by IP")
	}
	if h := matchZabbixHost(hosts, "", "srv-1", ""); h == nil || h.ID != "h1" {
		t.Fatal("expected match by technical hostname")
	}
	if h := matchZabbixHost(hosts, "", "", "server one"); h == nil || h.ID != "h1" {
		t.Fatal("expected case-insensitive match by visible name")
	}
	if h := matchZabbixHost(hosts, "10.0.0.9", "", ""); h != nil {
		t.Fatal("did not expect a match")
	}
}

func TestApplyZabbixNetworkTemplateItems(t *testing.T) {
	inst := &domain.MonitoringInstance{ID: "mi-net", Name: "switch-1"}
	items := []ZabbixItemValue{
		{HostID: "h2", Key: "icmpping", LastValue: "1"},
		{HostID: "h2", Key: "ifHCInOctets[Gi0/1]", Units: "bps", LastValue: "8388608"},
		{HostID: "h2", Key: "ifHCOutOctets[Gi0/1]", Units: "bps", LastValue: "4194304"},
	}
	m := applyZabbixItemValues(inst, "h2", items)
	if !m.IsOnline {
		t.Fatal("expected network host online via icmpping/interface items")
	}
	if m.NetDownloadMB != 1 || m.NetUploadMB != 0.5 {
		t.Fatalf("unexpected SNMP interface traffic: in=%v out=%v", m.NetDownloadMB, m.NetUploadMB)
	}
	if m.CPUPct != nil {
		t.Fatal("network host without CPU items must not fabricate CPU usage")
	}
}

func TestApplyZabbixPercentMemoryItems(t *testing.T) {
	inst := &domain.MonitoringInstance{ID: "mi-win", Name: "win-1"}
	items := []ZabbixItemValue{
		{HostID: "h3", Key: "vm.memory.size[total]", Units: "B", LastValue: "8589934592"},
		{HostID: "h3", Key: "vm.memory.size[pavailable]", Units: "%", LastValue: "25"},
		{HostID: "h3", Key: "vfs.fs.size[C:,pused]", Units: "%", LastValue: "60"},
	}
	m := applyZabbixItemValues(inst, "h3", items)
	if m.MemPct == nil || *m.MemPct != 75 {
		t.Fatalf("expected 75%% used from pavailable, got %v", m.MemPct)
	}
	if m.DiskPct == nil || *m.DiskPct != 60 {
		t.Fatalf("expected 60%% disk, got %v", m.DiskPct)
	}
}

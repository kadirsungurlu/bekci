import SwiftUI

struct ServersView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        NavigationStack {
            Group {
                if state.servers.isEmpty {
                    VStack(spacing: 10) {
                        Image(systemName: "server.rack").font(.largeTitle).foregroundStyle(.secondary)
                        Text(L("servers.empty")).font(.title3.weight(.semibold))
                        Text(L("servers.emptyHint")).font(.subheadline).foregroundStyle(.secondary)
                    }
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .padding(32)
                } else {
                    List(state.servers) { s in
                        NavigationLink(value: s.id) { row(s) }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(L("tab.servers"))
            .navigationDestination(for: Int.self) { id in ServerDetailView(serverId: id) }
        }
    }

    private func tone(_ s: ServerItem) -> Tone {
        if s.isOffline { return .down }
        if s.hasWarning { return .degraded }
        if s.inMaintenance == true { return .maintenance }
        return .ok
    }

    private func row(_ s: ServerItem) -> some View {
        HStack(spacing: 12) {
            StatusMark(tone: tone(s))
            VStack(alignment: .leading, spacing: 3) {
                Text(s.name).font(.body.weight(.semibold)).lineLimit(1)
                Text(subtitle(s)).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer(minLength: 8)
            if !s.isOffline {
                ResourceBar(cpu: s.latest?.cpu, mem: s.latest?.memPct, disk: s.latest?.diskPct)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    private func subtitle(_ s: ServerItem) -> String {
        if s.isOffline { return L("server.offline") }
        if s.hasWarning { return s.firingList.joined(separator: ", ") }
        return L("server.cpuMem", Fmt.percent(s.latest?.cpu), Fmt.percent(s.latest?.memPct))
    }
}

struct ServerDetailView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var item: ServerItem?

    private var s: ServerItem? { item ?? state.servers.first { $0.id == serverId } }

    var body: some View {
        ScrollView {
            if let s {
                VStack(alignment: .leading, spacing: 24) {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 8) {
                            StatusMark(tone: s.isOffline ? .down : (s.hasWarning ? .degraded : .ok))
                            Text(s.isOffline ? L("server.offline") : (s.hasWarning ? L("status.degraded") : L("server.online")))
                                .font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
                        }
                        Text(s.name).font(.title.weight(.semibold))
                        if let h = s.host {
                            Text([h.hostname, h.platform].compactMap { $0 }.joined(separator: ", "))
                                .font(.subheadline).foregroundStyle(.secondary)
                        }
                        if !s.firingList.isEmpty {
                            Text(s.firingList.joined(separator: ", ")).font(.body).foregroundStyle(Theme.degraded)
                        }
                    }
                    if let l = s.latest {
                        VStack(alignment: .leading, spacing: 14) {
                            SectionTitle(L("server.usage"))
                            meter(L("server.cpu"), l.cpu)
                            meter(L("server.memory"), l.memPct)
                            ForEach(l.disks ?? []) { d in meter(L("server.disk", d.mount), d.pct) }
                            if let up = l.uptime {
                                Text(L("server.uptime", Fmt.duration(up))).font(.subheadline).foregroundStyle(.secondary)
                            }
                        }
                    }
                    if let sec = s.security {
                        VStack(alignment: .leading, spacing: 6) {
                            SectionTitle(L("server.security"))
                            if let u = sec.updTotal { Text(L("server.updates", u, sec.updSecurity ?? 0)).font(.body) }
                            if sec.rebootRequired == true { Text(L("server.reboot")).font(.body).foregroundStyle(Theme.degraded) }
                        }
                    }
                    if let seen = s.lastSeenAt {
                        Text(L("server.lastSeen", Fmt.relative(seen, now: state.now))).font(.footnote).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(20)
            } else {
                ProgressView().padding(.top, 80)
            }
        }
        .background(Theme.background)
        .navigationBarTitleDisplayMode(.inline)
        .task { item = await state.serverDetail(serverId) }
    }

    private func meter(_ label: String, _ v: Double?) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(label).font(.body)
                Spacer()
                Text(Fmt.percent(v)).font(.body.monospacedDigit()).foregroundStyle(.secondary)
            }
            GeometryReader { g in
                ZStack(alignment: .leading) {
                    Capsule().fill(Theme.quiet)
                    Capsule().fill((v ?? 0) >= 90 ? Theme.degraded : Color.secondary)
                        .frame(width: max(3, g.size.width * min(max(v ?? 0, 0), 100) / 100))
                }
            }
            .frame(height: 6)
        }
        .accessibilityElement(children: .combine)
    }
}

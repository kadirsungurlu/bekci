import XCTest
import CryptoKit
@testable import Bekci

enum Fixture {
    static let home = #"""
{"maintenance":[],"open_incidents":[{"id":1,"kind":"monitor","monitor_id":1,"monitor_name":"bekci.app","started_at":1796301647,"resolved_at":0,"cause":"Bağlantı reddedildi","acked_at":0,"snoozed_until":0}],"problem_monitors":[{"id":1,"name":"bekci.app","type":"tcp","status":0,"open_incident_id":1}],"problem_monitors_more":false,"problem_servers":[],"summary":{"down":1,"incidents_24h":1,"maintenance":0,"paused":0,"pending":0,"total":3,"up":2,"uptime_24h":66.66666666666667},"time":1796301664}
"""#
    static let incident = #"""
{"incident":{"id":1,"kind":"monitor","monitor_id":1,"monitor_name":"bekci.app","started_at":1796301647,"resolved_at":0,"cause":"Bağlantı reddedildi","acked_at":0,"snoozed_until":0},"monitor":{"id":1,"name":"bekci.app","type":"tcp","target":"127.0.0.1:9","active":true,"status":0,"notify_partial":false,"in_maintenance":false},"location":"Ana sunucu","locations":[{"probe_id":0,"name":"Ana sunucu","status":"down","message":"Bağlantı reddedildi"}],"events":[{"id":2,"time":1796301647,"kind":"notify","location":"","message":"Bağlı etkin bildirim kanalı yok","data":{"event":"down","ok":false,"none":true}},{"id":1,"time":1796301647,"kind":"down","location":"Ana sunucu","message":"Bağlantı reddedildi","data":{"locations":[{"probe_id":0,"name":"Ana sunucu","status":"down","message":"Bağlantı reddedildi"}],"monitor":{"name":"bekci.app","type":"tcp","target":"127.0.0.1:9"}}}],"capture":{"time":1796301647,"location":"Ana sunucu","detail":{"kind":"tcp","diag":{"target":"127.0.0.1:9","port":9,"resolved":["127.0.0.1"],"attempts":[{"ip":"127.0.0.1","result":"refused","elapsed_ms":0,"error":"connect: connection refused"}],"timeout_ms":1999,"phase":"connect","error_class":"refused","raw_error":"dial tcp 127.0.0.1:9: connect: connection refused","ping":{"target":"127.0.0.1","sent":1,"received":1,"loss_pct":0,"min_ms":0.53,"avg_ms":0.53,"max_ms":0.53}}}},"captures":[{"time":1796301647,"location":"Ana sunucu","detail":{"kind":"tcp","diag":{"target":"127.0.0.1:9","port":9,"resolved":["127.0.0.1"],"attempts":[{"ip":"127.0.0.1","result":"refused","elapsed_ms":0,"error":"connect: connection refused"}],"timeout_ms":1999,"phase":"connect","error_class":"refused","raw_error":"dial tcp 127.0.0.1:9: connect: connection refused","ping":{"target":"127.0.0.1","sent":1,"received":1,"loss_pct":0,"min_ms":0.53,"avg_ms":0.53,"max_ms":0.53}}}}],"details":true,"updates":[]}
"""#
    static let login = #"""
{"device":{"id":1,"user_id":1,"username":"admin","name":"t","platform":"ios","app_version":"","locale":"","role":"admin","push_env":"","push":false,"created_at":1796301616,"last_used_at":0,"expires_at":0,"revoked_at":0,"current":true},"read_only":false,"role":"admin","token":"ubm_test","user":{"id":1,"username":"admin","display_name":"","role":"admin","must_change_password":false,"all_monitors":true,"two_factor_enabled":false,"servers":true,"lang":"","email":"","oidc":false,"theme":""},"version":"dev"}
"""#
    static let servers = #"""
{"servers":[{"id":3,"name":"CP","state":"online","last_seen_at":100,"firing":["disk"],"latest":{"cpu":31.5,"mem_total":8000,"mem_used":4000,"uptime":86400,"disks":[{"mount":"/","total":100,"used":91}]},"host":{"hostname":"cp","platform":"alma"},"security":{"upd_total":6,"upd_security":2,"reboot_required":false},"in_maintenance":false}]}
"""#
    static func decode<T: Decodable>(_ s: String, as: T.Type = T.self) throws -> T {
        try Wire.decoder.decode(T.self, from: Data(s.utf8))
    }
}

final class ModelTests: XCTestCase {
    func testHome() throws {
        let h: Home = try Fixture.decode(Fixture.home)
        XCTAssertEqual(h.summary.down, 1)
        XCTAssertEqual(h.problemMonitors.first?.openIncidentId, 1)
        XCTAssertTrue(h.openIncidents[0].isOpen)
        XCTAssertFalse(h.openIncidents[0].isAcked)
        XCTAssertEqual(h.summary.uptime24h ?? 0, 66.67, accuracy: 0.01)
        XCTAssertEqual(h.summary.incidents24h, 1)
    }

    func testMonitors() throws {
        let json = #"[{"id":2,"name":"b","type":"http","active":true,"status":1,"uptime_24h":99.5,"pings":[-1,120,-1],"in_maintenance":false,"open_incident_id":null,"config":{}},{"id":1,"name":"a","type":"tcp","active":false,"status":0,"uptime_24h":null,"open_incident_id":7}]"#
        let m: [MonitorItem] = try Fixture.decode(json)
        XCTAssertEqual(m[0].uptime24h, 99.5)
        XCTAssertEqual(m[0].lastPing, 120)
        XCTAssertTrue(m[1].isPaused)
        XCTAssertEqual(m[1].openIncidentId, 7)
        XCTAssertEqual(MonitorOrder.sorted(m).map(\.id), [2, 1])
    }

    func testIncidentDetail() throws {
        let d: IncidentDetail = try Fixture.decode(Fixture.incident)
        XCTAssertEqual(d.monitor?.name, "bekci.app")
        XCTAssertEqual(d.locations?.first?.status, "down")
        XCTAssertFalse((d.events ?? []).isEmpty)
    }

    /// Elle olay (536): panelin manualIncidentDetail yanıtı ve POST gövdesi.
    func testManualIncident() throws {
        let s = #"{"incident":{"id":7,"kind":"manual","monitor_id":0,"monitor_name":"","started_at":10,"resolved_at":0,"cause":"","page_id":2,"page_title":"Durum","title":"Gecikme","severity":"critical","state":"identified","created_by":"kadir","acked_at":0,"snoozed_until":0},"monitor":{"id":0,"name":"","type":"","target":"","active":false,"status":0},"location":"","locations":[],"events":[],"capture":null,"details":false,"updates":[{"id":3,"incident_id":7,"time":20,"state":"identified","body":"Neden bulundu"}],"affected":[{"id":5,"name":"mail"}]}"#
        let d: IncidentDetail = try Fixture.decode(s)
        XCTAssertTrue(d.incident.isManual)
        XCTAssertEqual(d.incident.severity, "critical")
        XCTAssertEqual(d.incident.pageId, 2)
        XCTAssertEqual(d.updates?.first?.state, "identified")
        XCTAssertEqual(d.affected?.first?.name, "mail")
        let body = ManualIncidentBody(pageId: 2, title: "T", severity: "major", monitorIds: [5], state: "investigating", body: "x")
        let obj = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(obj?["page_id"] as? Int, 2)
        XCTAssertEqual(obj?["monitor_ids"] as? [Int], [5])
    }

    func testLogin() throws {
        let r: LoginResult = try Fixture.decode(Fixture.login)
        XCTAssertEqual(r.role, "admin")
        XCTAssertEqual(r.device.id, 1)
        XCTAssertFalse(r.readOnly)
    }

    func testServers() throws {
        let r: ServersResponse = try Fixture.decode(Fixture.servers)
        let s = try XCTUnwrap(r.servers.first)
        XCTAssertTrue(s.hasWarning)
        XCTAssertEqual(try XCTUnwrap(s.latest?.memPct), 50, accuracy: 0.01)
        XCTAssertEqual(try XCTUnwrap(s.latest?.diskPct), 91, accuracy: 0.01)
    }

    func testAddress() {
        XCTAssertEqual(Wire.normalizeAddress("panel.ornek.com")?.scheme, "https")
        XCTAssertEqual(Wire.normalizeAddress("panel.ornek.com")?.host, "panel.ornek.com")
        // Güvenlik 3/3 Ş2, D8: yönlendirme yalnız aynı kökene; http adresi şifresiz sayılır.
        let a = URL(string: "https://panel.ornek.com")!
        XCTAssertTrue(Wire.sameOrigin(a, URL(string: "https://PANEL.ornek.com:443/api/x")!))
        XCTAssertFalse(Wire.sameOrigin(a, URL(string: "https://baska.ornek.com/api/x")!))
        XCTAssertFalse(Wire.sameOrigin(a, URL(string: "http://panel.ornek.com/api/x")!))
        XCTAssertFalse(Wire.sameOrigin(a, URL(string: "https://panel.ornek.com:8443/api/x")!))
        XCTAssertTrue(Wire.isInsecure(Wire.normalizeAddress("http://10.0.0.5:8080")!))
        XCTAssertFalse(Wire.isInsecure(Wire.normalizeAddress("10.0.0.5")!))
    }
}

final class SentenceTests: XCTestCase {
    private func home(down: Int, warn: Int, total: Int = 5, paused: Int = 0) throws -> Home {
        var h: Home = try Fixture.decode(Fixture.home)
        h.summary.total = total
        h.summary.paused = paused
        h.problemMonitors = (0..<down).map { ProblemMonitor(id: $0, name: "m\($0)", type: "http", status: 0, openIncidentId: nil) }
        h.problemServers = (0..<warn).map { ProblemServer(id: $0, name: "s\($0)", state: "online", firing: ["cpu"], lastSeenAt: nil) }
        return h
    }

    func testCalm() throws {
        let s = StatusSentence.make(home: try home(down: 0, warn: 0, total: 5, paused: 1), serverCount: 2)
        XCTAssertEqual(s.severity, .calm)
        XCTAssertEqual(s.lines, [.allOk(monitors: 4, servers: 2)])
    }

    func testEmpty() throws {
        let s = StatusSentence.make(home: try home(down: 0, warn: 0, total: 0), serverCount: 0)
        XCTAssertEqual(s.lines, [.empty])
    }

    func testDown() throws {
        let s = StatusSentence.make(home: try home(down: 2, warn: 1), serverCount: 3)
        XCTAssertEqual(s.severity, .down)
        XCTAssertEqual(s.lines, [.monitorsDown(2), .serversWarning(1)])
    }

    func testDegraded() throws {
        let s = StatusSentence.make(home: try home(down: 0, warn: 2), serverCount: 3)
        XCTAssertEqual(s.severity, .degraded)
        XCTAssertEqual(s.lines, [.serversWarning(2)])
    }
}

final class StripTests: XCTestCase {
    func testBuckets() {
        let now = 1_000_000
        let pts = [SeriesPoint(t: now - 100, s: 0, p: nil), SeriesPoint(t: now - 24 * 3600 + 10, s: 1, p: 5)]
        let b = Strip.buckets(points: pts, now: now)
        XCTAssertEqual(b.count, 48)
        XCTAssertEqual(b.first, .some(false))
        XCTAssertEqual(b.last, .some(true))
        XCTAssertNil(b[10])
    }

    func testDurationFormat() {
        XCTAssertFalse(Fmt.duration(125).isEmpty)
    }
}

/// İmza metni panelle aynı olmalı: internal/api/mobile_confirm_test.go TestConfirmMessageVector ile aynı vektör.
final class ConfirmSigTests: XCTestCase {
    private func hex(_ d: Data) -> String { SHA256.hash(data: d).map { String(format: "%02x", $0) }.joined() }

    func testConfirmMessageVector() {
        let m = ConfirmSig.message(method: "POST", uri: "/api/mobile/devices/current/manage", unix: 1764806400,
                                   body: Data(#"{"on":true,"password":"parola"}"#.utf8))
        XCTAssertEqual(String(decoding: m, as: UTF8.self),
                       "bekci-onay-v1\nPOST\n/api/mobile/devices/current/manage\n1764806400\n04c04e3058364c78c798602f5f088a5adf65ee5a64714824c2d1c3f0536b6dae")
        XCTAssertEqual(hex(m), "cf8741f258b62012dd856a4db789b296517ca45e3c5d32c50390697ea3f57841")

        let d = ConfirmSig.message(method: "DELETE", uri: "/api/mobile/devices/7", unix: 1764806400, body: Data())
        XCTAssertEqual(String(decoding: d, as: UTF8.self),
                       "bekci-onay-v1\nDELETE\n/api/mobile/devices/7\n1764806400\ne3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
        XCTAssertEqual(hex(d), "7d8d04a9e1dba8aa46c34fd3fb42c868beb36d9251835b17a468aa488a975408")
        XCTAssertEqual(ConfirmSig.headerValue(unix: 5, signature: Data([1, 2, 3])), "v1.5.AQID")
    }

    func testConfirmRequiredAndDevices() throws {
        let e = try Fixture.decode(#"{"error":"x","code":"confirm_required","reason":"no_key"}"#, as: APIErrorBody.self)
        XCTAssertEqual(e.reason, "no_key")
        let list = try Fixture.decode(#"[{"id":4,"user_id":1,"username":"a","name":"iPad","platform":"ios","manage":true,"confirm_key_at":10,"current":false,"access":"manage","revoked_at":0}]"#,
                                      as: [MobileDeviceItem].self)
        XCTAssertEqual(list.first?.access, "manage")
        XCTAssertEqual(list.first?.confirmKeyAt, 10)
        let info = try Fixture.decode(#"{"app":"bekci","version":"1","panel_id":"p","mobile_api":1,"min_app_api":1,"features":{"mobile_manage":false,"confirm_sig":true}}"#,
                                      as: PanelInfo.self)
        XCTAssertEqual(info.features?.mobileManage, false)
        XCTAssertEqual(info.features?.confirmSig, true)
    }
}

/// GUV3-O2: bildirim eylemi yalnız aynı panelin yükünde işlenir.
final class PushPanelTests: XCTestCase {
    func testPushMatches() {
        XCTAssertTrue(Account.pushMatches(payloadPanel: "p1", accountPanel: "p1"))
        XCTAssertFalse(Account.pushMatches(payloadPanel: "p2", accountPanel: "p1"))
        XCTAssertFalse(Account.pushMatches(payloadPanel: nil, accountPanel: "p1"))
        XCTAssertFalse(Account.pushMatches(payloadPanel: "p1", accountPanel: nil))
        XCTAssertFalse(Account.pushMatches(payloadPanel: "", accountPanel: ""))
    }

    func testOldAccountDecodes() throws {
        let old = #"{"address":"https://a","panelName":"a","username":"u","role":"admin","readOnly":false,"deviceId":1,"deviceName":"i","panelVersion":"1","demo":false}"#
        let acc = try JSONDecoder().decode(Account.self, from: Data(old.utf8))
        XCTAssertNil(acc.panelId)
    }
}

/// Parallel: async let yerine geçen eşzamanlı istek (SAĞLAM-IOSASYNC1).
final class ParallelTests: XCTestCase {
    private actor Gate {
        private var started = 0
        func enter() { started += 1 }
        var count: Int { started }
    }

    /// İki istek birbirini bekler: sırayla çalışsalardı ilki hiç bitmezdi.
    func testRunsConcurrently() async throws {
        let gate = Gate()
        let op: @Sendable () async throws -> Int = {
            await gate.enter()
            for _ in 0..<500 {
                if await gate.count == 2 { return 1 }
                try await Task.sleep(nanoseconds: 10_000_000)
            }
            return 0
        }
        let a = Parallel(op), b = Parallel(op)
        let (x, y) = try await (a.value, b.value)
        XCTAssertEqual(x + y, 2)
    }

    func testErrorPassesThrough() async {
        let p = Parallel<Int> { throw BekciError.unauthorized }
        do {
            _ = try await p.value
            XCTFail("hata bekleniyordu")
        } catch {
            XCTAssertEqual(error as? BekciError, .unauthorized)
        }
    }

    /// Ekran kapanınca (bekleyen görev iptal) istek de iptal olur; 30 sn beklemez.
    func testCancelReachesRequest() async {
        let cancelled = expectation(description: "istek iptal edildi")
        let outer = Task {
            let p = Parallel<Int> {
                do { try await Task.sleep(nanoseconds: 30_000_000_000) } catch { cancelled.fulfill(); throw error }
                return 1
            }
            return try? await p.value
        }
        try? await Task.sleep(nanoseconds: 100_000_000)
        outer.cancel()
        await fulfillment(of: [cancelled], timeout: 5)
        let v = await outer.value
        XCTAssertNil(v)
    }
}

final class MiniChartTests: XCTestCase {
    /// Eşiğe yapışık seri (disk %91, eşik %90) yakınlaşır; geniş aralıklı seri 0-100 kalır.
    func testLowerBound() {
        XCTAssertEqual(TZMiniChart.lowerBound([90.6, nil, 91.2], threshold: 90), 80)
        XCTAssertEqual(TZMiniChart.lowerBound([81, 84], threshold: 90), 70)
        XCTAssertEqual(TZMiniChart.lowerBound([20, 91], threshold: 90), 0)
        XCTAssertEqual(TZMiniChart.lowerBound([91, 92], threshold: nil), 0)
        XCTAssertEqual(TZMiniChart.lowerBound([], threshold: 90), 0)
        XCTAssertEqual(TZMiniChart.lowerBound([3, 4], threshold: 5), 0)
    }
}

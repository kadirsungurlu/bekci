import UIKit
import XCTest

/// Ekran görüntüleri: demo kipinde (-BekciDemo) simülatörde alınır, ek olarak saklanır.
/// Durum (kesinti var + sorunsuz), Olaylar, olay ayrıntısı, Sunucular, Daha fazla; TR/EN x açık/koyu.
/// Sekmelere dilden bağımsız sırayla basılır: 0 Durum, 1 İzleyiciler, 2 Olaylar, 3 Sunucular, 4 Daha fazla.
final class ScreenshotTests: XCTestCase {
    override func setUp() {
        super.setUp()
        continueAfterFailure = false
    }

    private func launch(dark: Bool, lang: String, scenario: String, extra: [String] = []) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-BekciDemo", "-BekciDemoScenario", scenario,
                               "-AppleLanguages", "(\(lang))", "-AppleLocale", lang == "tr" ? "tr_TR" : "en_US",
                               dark ? "-BekciForceDark" : "-BekciForceLight"] + extra
        app.launch()
        return app
    }

    private func snap(_ name: String) {
        sleep(1)
        let a = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        a.name = name
        a.lifetime = .keepAlways
        add(a)
    }

    /// Geri: taslak başlığındaki özel düğme (nav.back), yoksa sistem gezinme çubuğu.
    private func goBack(_ app: XCUIApplication) {
        // Yığında birden çok nav.back olabilir (gizli önceki ekran): dokunulabilir olanı seç.
        let all = app.buttons.matching(identifier: "nav.back")
        _ = all.firstMatch.waitForExistence(timeout: 2)
        for i in 0..<all.count {
            let b = all.element(boundBy: i)
            if b.isHittable { b.tap(); sleep(1); return }
        }
        let sys = app.navigationBars.buttons.element(boundBy: 0)
        if sys.exists && sys.isHittable { sys.tap() } else {
            // Son çare: soldan kaydırarak geri.
            let s = app.coordinate(withNormalizedOffset: CGVector(dx: 0.01, dy: 0.5))
            s.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.8, dy: 0.5)))
        }
        sleep(1)
    }

    /// iPad (regular genişlik): sekme çubuğu yerine kenar çubuğu (NavigationSplitView); tabBars yoksa
    /// sekmeyi (TR ya da EN) etiketiyle düğme, hücre veya metin olarak arar.
    private static let tabLabels: [[String]] = [["Durum", "Status"], ["İzleyiciler", "Monitors"],
                                                ["Olaylar", "Incidents"], ["Sunucular", "Servers"], ["Daha fazla", "More"]]
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    private func tabElement(_ app: XCUIApplication, _ i: Int) -> XCUIElement {
        let bar = app.tabBars.buttons.element(boundBy: i)
        if bar.exists || !isPad { return bar }
        for label in Self.tabLabels[i] {
            // Kenar çubuğu satırı (NavigationSplitView listesi) hücre olarak gelir; rozetli satırın
            // etiketi "Olaylar, 3" olabilir: önce tam eşleşme, sonra önek.
            for q in [app.cells, app.buttons, app.staticTexts] {
                var e = q.matching(NSPredicate(format: "label == %@", label)).firstMatch
                if !e.exists { e = q.matching(NSPredicate(format: "label BEGINSWITH %@", label + ",")).firstMatch }
                if e.exists { return e }
            }
        }
        return bar
    }

    /// Ana ekran hazır mı: iPhone'da sekme çubuğu, iPad'de herhangi bir sekme öğesi.
    private func waitMain(_ app: XCUIApplication) -> Bool {
        let deadline = Date().addingTimeInterval(30)
        while Date() < deadline {
            if tabElement(app, 0).exists { return true }
            sleep(1)
        }
        return false
    }

    private func tab(_ app: XCUIApplication, _ i: Int) {
        tabElement(app, i).tap()
        sleep(1)
    }

    private func run(dark: Bool, lang: String) {
        let tag = "\(lang)-\(dark ? "koyu" : "acik")"
        let app = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(app.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(2)
        snap("01-durum-sorun-\(tag)")
        // İzleyiciler: taslak kesintili senaryoyu gösterir.
        tab(app, 1)
        sleep(1)
        snap("07-izleyiciler-\(tag)")
        tab(app, 2)
        snap("02-olaylar-\(tag)")
        // Satır birleşik erişilebilirlik öğesi: metin bulunamazsa etiketi adla başlayan düğme.
        let irow = app.staticTexts["bekci.app"].firstMatch
        if irow.waitForExistence(timeout: 5) { irow.tap() } else {
            app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "bekci.app")).firstMatch.tap()
        }
        sleep(2)
        snap("03-olay-ayrinti-\(tag)")
        // Ayrıntıda sistem gezinme çubuğu gizli: kendi geri düğmesi (nav.back).
        goBack(app)
        tab(app, 3)
        snap("04-sunucular-\(tag)")
        // Sunucu yönetimi (540): kurallar, kural düzenle (24 sa grafik + eşik), sertifikalar, denetimler.
        var srow = app.staticTexts["CP Server"].firstMatch
        if !srow.waitForExistence(timeout: 10) {
            srow = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "CP Server")).firstMatch
        }
        if srow.waitForExistence(timeout: 5) {
            srow.tap()
            sleep(2)
            snap("14-sunucu-ayrinti-\(tag)")
            // Yönetim bölümü ayrıntının en sonunda.
            for _ in 0..<4 where !app.buttons["sm.rules"].firstMatch.isHittable { app.swipeUp() }
            let shots: [(String, String)] = [("sm.rules", "15-sunucu-kurallar"), ("sm.channels", "19-sunucu-kanallar"), ("sm.certs", "17-sunucu-sertifikalar"), ("sm.checks", "18-sunucu-denetimler")]
            for (id, name) in shots {
                let link = app.buttons[id].firstMatch
                guard link.waitForExistence(timeout: 5) else { continue }
                link.tap()
                sleep(2)
                snap("\(name)-\(tag)")
                if id == "sm.rules" {
                    let disk = app.buttons["rule.disk"].firstMatch
                    if disk.waitForExistence(timeout: 5) {
                        disk.tap()
                        sleep(2)
                        snap("16-sunucu-kural-duzenle-\(tag)")
                        goBack(app)
                        sleep(1)
                    }
                }
                goBack(app)
                sleep(1)
            }
        }
        tab(app, 4)
        snap("05-daha-fazla-\(tag)")
        // Bakım listesi ve Bakım planla (537).
        let maintRow = app.staticTexts[lang == "tr" ? "Bakım" : "Maintenance"].firstMatch
        if maintRow.waitForExistence(timeout: 10) {
            maintRow.tap()
            sleep(2)
            snap("12-bakim-\(tag)")
            let plan = app.buttons["maint.plan"].firstMatch
            if plan.waitForExistence(timeout: 10) {
                plan.tap()
                sleep(2)
                snap("13-bakim-planla-\(tag)")
            }
        }
        app.terminate()
        // Durum sayfaları, sayfa duyuruları ve duyuru formu (538).
        let pg = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(pg.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(pg, 4)
        let pagesRow = pg.staticTexts[lang == "tr" ? "Durum sayfaları" : "Status pages"].firstMatch
        if pagesRow.waitForExistence(timeout: 10) {
            pagesRow.tap()
            sleep(2)
            snap("17-durum-sayfalari-\(tag)")
            let page = pg.staticTexts["Kadir durum"].firstMatch
            if page.waitForExistence(timeout: 10) {
                page.tap()
                sleep(2)
                snap("18-duyurular-\(tag)")
                let add = pg.buttons["ann.add"].firstMatch
                if add.waitForExistence(timeout: 10) {
                    add.tap()
                    sleep(2)
                    snap("19-duyuru-ekle-\(tag)")
                }
            }
        }
        pg.terminate()
        // Bildirim kanalları listesi ve kanal ayrıntısı (539).
        let ch = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(ch.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(ch, 4)
        let chRow = ch.staticTexts[lang == "tr" ? "Bildirim kanalları" : "Notification channels"].firstMatch
        if chRow.waitForExistence(timeout: 10) {
            chRow.tap()
            sleep(2)
            snap("20-bildirim-kanallari-\(tag)")
            let tg = ch.staticTexts["Telegram nöbet"].firstMatch
            if tg.waitForExistence(timeout: 10) {
                tg.tap()
                sleep(2)
                snap("21-kanal-ayrinti-\(tag)")
            }
        }
        ch.terminate()
        // Yönetici ekranları (542): kullanıcılar, kullanıcı ayrıntısı, işlem kaydı, ayarlar, lisans.
        let ad = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(ad.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(ad, 4)
        sleep(1)
        ad.swipeUp()
        let tr = lang == "tr"
        let screens: [(String, String)] = [(tr ? "Kullanıcılar" : "Users", "22-kullanicilar"),
                                           (tr ? "İşlem kaydı" : "Audit log", "24-islem-kaydi"),
                                           (tr ? "Ayarlar" : "Settings", "25-ayarlar"),
                                           (tr ? "Lisans" : "License", "26-lisans")]
        for (label, name) in screens {
            let r = ad.staticTexts[label].firstMatch
            guard r.waitForExistence(timeout: 10) else { continue }
            r.tap()
            sleep(2)
            snap("\(name)-\(tag)")
            if name == "22-kullanicilar" {
                let u = ad.staticTexts["Nöbetçi ekip"].firstMatch
                if u.waitForExistence(timeout: 5) {
                    u.tap()
                    sleep(1)
                    snap("23-kullanici-\(tag)")
                    goBack(ad)
                    sleep(1)
                }
            }
            goBack(ad)
            sleep(1)
        }
        ad.terminate()
        // Kontrol noktaları, nokta ayrıntısı (bağlantılar), etiketler ve etiket formu (541).
        let pt = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(pt.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(pt, 4)
        sleep(1)
        let pr = pt.staticTexts[tr ? "Kontrol noktaları" : "Probes"].firstMatch
        if pr.waitForExistence(timeout: 10) {
            pr.tap()
            sleep(2)
            snap("40-kontrol-noktalari-\(tag)")
            let fra = pt.buttons["probe.3"].firstMatch
            if fra.waitForExistence(timeout: 5) {
                fra.tap()
                sleep(2)
                snap("41-nokta-ayrinti-\(tag)")
                goBack(pt)
                sleep(1)
            }
            goBack(pt)
            sleep(1)
        }
        let tg = pt.staticTexts[tr ? "Etiketler" : "Tags"].firstMatch
        if tg.waitForExistence(timeout: 10) {
            tg.tap()
            sleep(2)
            snap("42-etiketler-\(tag)")
            let w = pt.buttons["tag.1"].firstMatch
            if w.waitForExistence(timeout: 5) {
                w.tap()
                sleep(2)
                snap("43-etiket-formu-\(tag)")
            }
        }
        pt.terminate()

        let calm = launch(dark: dark, lang: lang, scenario: "calm")
        XCTAssertTrue(calm.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(2)
        snap("06-durum-sorunsuz-\(tag)")
        tab(calm, 1)
        let row = calm.staticTexts[lang == "tr" ? "Sipariş takip portalı, yönetim girişi" : "Order tracking portal, admin login"].firstMatch
        if row.waitForExistence(timeout: 10) {
            row.tap()
            sleep(3)
            snap("09-izleyici-ayrinti-\(tag)")
        }
        calm.terminate()

        // Elle olay (536): ayrıntı (güncellemeler), güncelleme yaz, olay aç formu.
        let man = launch(dark: dark, lang: lang, scenario: "calm")
        XCTAssertTrue(man.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(man, 2)
        let mrow = man.staticTexts[lang == "tr" ? "E-posta gönderiminde gecikme" : "Email delivery delayed"].firstMatch
        if mrow.waitForExistence(timeout: 10) {
            mrow.tap()
            sleep(2)
            snap("12-elle-olay-\(tag)")
            let upd = man.buttons["mi.update"].firstMatch
            if upd.waitForExistence(timeout: 5) {
                upd.tap()
                snap("13-olay-guncelle-\(tag)")
                goBack(man)
                sleep(1)
            }
            goBack(man)
            sleep(1)
        }
        let plus = man.buttons["incidents.new"].firstMatch
        if plus.waitForExistence(timeout: 5) {
            plus.tap()
            sleep(2)
            snap("14-olay-ac-\(tag)")
        }
        man.terminate()

        // Onay alt sayfası (Face ID ile sil, silinecek 90 günlük geçmiş şeridi).
        let conf = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciConfirmDemo"])
        XCTAssertTrue(conf.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(7)
        snap("11-onay-\(tag)")
        conf.terminate()

        // İzleyici düzenle formu (örnek izleyici 7: uzun ad ve adres).
        let edit = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciEditDemo"])
        XCTAssertTrue(edit.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(4)
        snap("12-izleyici-duzenle-\(tag)")
        edit.terminate()

        // İzleyici eylemleri (535): uzun basınca menü ve Seç kipi (toplu duraklat, sürdür, etiket ekle).
        let act = launch(dark: dark, lang: lang, scenario: "calm")
        XCTAssertTrue(act.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        tab(act, 1)
        let arow = act.staticTexts["panel.kadir.app"].firstMatch
        if arow.waitForExistence(timeout: 10) {
            arow.press(forDuration: 1.2)
            sleep(1)
            snap("15-izleyici-menu-\(tag)")
            act.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.08)).tap()
            sleep(1)
        }
        let sel = act.buttons["monitors.select"].firstMatch
        if sel.waitForExistence(timeout: 5) {
            sel.tap()
            sleep(1)
            for name in ["panel.kadir.app", "bekci.app"] {
                let r = act.staticTexts[name].firstMatch
                if r.waitForExistence(timeout: 3) { r.tap() }
            }
            snap("16-secim-\(tag)")
        }
        act.terminate()
    }

    /// Widget ve kilit ekranı görünümleri (uygulama içi galeri, örnek veri).
    private func widgets(dark: Bool, lang: String) {
        let app = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciWidgetGallery"])
        XCTAssertTrue(app.scrollViews.firstMatch.waitForExistence(timeout: 30))
        sleep(2)
        snap("10-widget-\(lang)-\(dark ? "koyu" : "acik")")
        app.terminate()
        // Kilit ekranı (taslak S.lock): duvar kağıdı, saat, aksesuarlar, Canlı Etkinlik.
        let lock = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciWidgetGallery", "-BekciLockGallery"])
        XCTAssertTrue(lock.otherElements["kilit-ekrani"].firstMatch.waitForExistence(timeout: 30)
                      || lock.staticTexts.firstMatch.waitForExistence(timeout: 5))
        sleep(2)
        snap("10-kilit-\(lang)-\(dark ? "koyu" : "acik")")
        lock.terminate()
    }

    func testWidgetsLight() { widgets(dark: false, lang: "tr") }
    func testWidgetsDark() { widgets(dark: true, lang: "tr") }
    func testWidgetsEn() { widgets(dark: false, lang: "en") }

    /// iPad 13" (ASC 2064x2752): yalnız ana ekranlar 01-07, açık tema. iPhone'da atlanır;
    /// iPhone testleri iPad'de çalıştırılmaz (iş akışı -only-testing ile seçer).
    private func ipadRun(lang: String) throws {
        try XCTSkipUnless(isPad, "yalnız iPad")
        let tag = "\(lang)-acik"
        let app = launch(dark: false, lang: lang, scenario: "problem")
        XCTAssertTrue(waitMain(app))
        sleep(2)
        snap("01-durum-sorun-\(tag)")
        // İzleyiciler: taslak kesintili senaryoyu gösterir.
        tab(app, 1)
        sleep(1)
        snap("07-izleyiciler-\(tag)")
        tab(app, 2)
        snap("02-olaylar-\(tag)")
        let irow = app.staticTexts["bekci.app"].firstMatch
        if irow.waitForExistence(timeout: 5) { irow.tap() } else {
            app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "bekci.app")).firstMatch.tap()
        }
        sleep(2)
        snap("03-olay-ayrinti-\(tag)")
        goBack(app)
        tab(app, 3)
        snap("04-sunucular-\(tag)")
        tab(app, 4)
        snap("05-daha-fazla-\(tag)")
        // Kenar çubuğunun hesap satırı başka sekmeden Daha fazla > Hesap ekranını açar.
        tab(app, 0)
        let account = app.buttons["sidebar.account"].firstMatch
        XCTAssertTrue(account.waitForExistence(timeout: 5))
        account.tap()
        sleep(2)
        snap("08-hesap-\(tag)")
        app.terminate()
        let calm = launch(dark: false, lang: lang, scenario: "calm")
        XCTAssertTrue(waitMain(calm))
        sleep(2)
        snap("06-durum-sorunsuz-\(tag)")
        calm.terminate()
    }

    func testIPadTr() throws { try ipadRun(lang: "tr") }
    func testIPadEn() throws { try ipadRun(lang: "en") }

    func testTrLight() { run(dark: false, lang: "tr") }
    func testTrDark() { run(dark: true, lang: "tr") }
    func testEnLight() { run(dark: false, lang: "en") }
    func testEnDark() { run(dark: true, lang: "en") }

    /// Dynamic Type en büyük erişilebilirlik boyu + XCTest erişilebilirlik denetimi
    /// (etiketsiz öğe, kırpılan metin, Dynamic Type desteklemeyen metin). Bulgular testi
    /// düşürmez, "a11y-<ekran>" metin eki olarak yazılır.
    func testDynamicTypeAndVoiceOver() {
        for lang in ["tr", "en"] {
            let app = launch(dark: false, lang: lang, scenario: "problem",
                             extra: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
            XCTAssertTrue(app.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
            sleep(2)
            for (i, name) in ["durum", "izleyiciler", "olaylar", "sunucular", "daha-fazla"].enumerated() {
                if i > 0 { tab(app, i) }
                snap("30-dt-\(name)-\(lang)")
                if lang == "tr" { audit(app, "a11y-\(name)") }
            }
            app.terminate()
        }
    }

    private func audit(_ app: XCUIApplication, _ name: String) {
        var lines: [String] = []
        do {
            try app.performAccessibilityAudit(for: [.sufficientElementDescription, .dynamicType, .textClipped]) { issue in
                lines.append("\(issue.auditType): \(issue.compactDescription) | \(issue.element?.label ?? "-") | \(issue.element?.identifier ?? "")")
                return true
            }
        } catch {
            lines.append("audit error: \(error)")
        }
        let a = XCTAttachment(string: lines.isEmpty ? "temiz" : lines.joined(separator: "\n"))
        a.name = name
        a.lifetime = .keepAlways
        add(a)
    }

    /// Giriş ekranı (SSO düğmesi dahil) ve 519 Face ID kilit ekranı: TR/EN x açık/koyu.
    /// -BekciForce* demo oturumu açmaz; -BekciLockDemo kilitli görünümü doğrulamasız gösterir.
    func testSignIn() {
        for lang in ["tr", "en"] {
            for dark in [false, true] {
                let tag = "\(lang)-\(dark ? "koyu" : "acik")"
                let app = XCUIApplication()
                app.launchArguments = ["-AppleLanguages", "(\(lang))", "-AppleLocale", lang == "tr" ? "tr_TR" : "en_US",
                                       dark ? "-BekciForceDark" : "-BekciForceLight"]
                app.launch()
                XCTAssertTrue(app.buttons[lang == "tr" ? "Giriş yap" : "Sign in"].waitForExistence(timeout: 30))
                snap("08-giris-\(tag)")
                app.swipeUp()
                snap("08-giris-alt-\(tag)")
                app.terminate()
                let lock = XCUIApplication()
                lock.launchArguments = ["-BekciLockDemo", "-AppleLanguages", "(\(lang))",
                                        "-AppleLocale", lang == "tr" ? "tr_TR" : "en_US",
                                        dark ? "-BekciForceDark" : "-BekciForceLight"]
                lock.launch()
                _ = lock.staticTexts["Bekci"].waitForExistence(timeout: 30)
                snap("09-kilit-uygulama-\(tag)")
                lock.terminate()
            }
        }
    }
}

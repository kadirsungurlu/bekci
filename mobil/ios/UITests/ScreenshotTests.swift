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

    private func tab(_ app: XCUIApplication, _ i: Int) {
        app.tabBars.buttons.element(boundBy: i).tap()
        sleep(1)
    }

    private func run(dark: Bool, lang: String) {
        let tag = "\(lang)-\(dark ? "koyu" : "acik")"
        let app = launch(dark: dark, lang: lang, scenario: "problem")
        XCTAssertTrue(app.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(2)
        snap("01-durum-sorun-\(tag)")
        tab(app, 2)
        snap("02-olaylar-\(tag)")
        app.staticTexts["bekci.app"].firstMatch.tap()
        snap("03-olay-ayrinti-\(tag)")
        tab(app, 3)
        snap("04-sunucular-\(tag)")
        tab(app, 4)
        snap("05-daha-fazla-\(tag)")
        app.terminate()

        let calm = launch(dark: dark, lang: lang, scenario: "calm")
        XCTAssertTrue(calm.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(2)
        snap("06-durum-sorunsuz-\(tag)")
        tab(calm, 1)
        snap("07-izleyiciler-\(tag)")
        let row = calm.staticTexts["panel.kadir.app"].firstMatch
        if row.waitForExistence(timeout: 10) {
            row.tap()
            sleep(3)
            snap("09-izleyici-ayrinti-\(tag)")
        }
        calm.terminate()

        // Onay alt sayfası (Face ID ile sil, silinecek 90 günlük geçmiş şeridi).
        let conf = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciConfirmDemo"])
        XCTAssertTrue(conf.tabBars.buttons.element(boundBy: 0).waitForExistence(timeout: 30))
        sleep(3)
        snap("11-onay-\(tag)")
        conf.terminate()
    }

    /// Widget ve kilit ekranı görünümleri (uygulama içi galeri, örnek veri).
    private func widgets(dark: Bool, lang: String) {
        let app = launch(dark: dark, lang: lang, scenario: "problem", extra: ["-BekciWidgetGallery"])
        XCTAssertTrue(app.scrollViews.firstMatch.waitForExistence(timeout: 30))
        sleep(2)
        snap("10-widget-\(lang)-\(dark ? "koyu" : "acik")")
        app.terminate()
    }

    func testWidgetsLight() { widgets(dark: false, lang: "tr") }
    func testWidgetsDark() { widgets(dark: true, lang: "tr") }
    func testWidgetsEn() { widgets(dark: false, lang: "en") }

    func testTrLight() { run(dark: false, lang: "tr") }
    func testTrDark() { run(dark: true, lang: "tr") }
    func testEnLight() { run(dark: false, lang: "en") }
    func testEnDark() { run(dark: true, lang: "en") }

    func testSignIn() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(tr)", "-AppleLocale", "tr_TR"]
        app.launch()
        XCTAssertTrue(app.buttons["Giriş yap"].waitForExistence(timeout: 30))
        snap("08-giris-acik")
    }
}

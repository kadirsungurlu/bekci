import XCTest

/// Ekran görüntüleri: demo kipinde (-BekciDemo) simülatörde alınır, ek olarak saklanır.
final class ScreenshotTests: XCTestCase {
    override func setUp() {
        super.setUp()
        continueAfterFailure = false
    }

    private func launch(dark: Bool, scenario: String = "problem") -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-BekciDemo", "-BekciDemoScenario", scenario,
                               "-AppleLanguages", "(tr)", "-AppleLocale", "tr_TR",
                               "-AppleInterfaceStyle", dark ? "Dark" : "Light"]
        XCUIDevice.shared.appearance = dark ? .dark : .light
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

    private func run(dark: Bool) {
        let tag = dark ? "koyu" : "acik"
        let app = launch(dark: dark)
        XCTAssertTrue(app.tabBars.buttons["Durum"].waitForExistence(timeout: 30))
        sleep(2)
        snap("01-durum-sorun-\(tag)")
        app.tabBars.buttons["Olaylar"].tap()
        sleep(1)
        snap("02-olaylar-\(tag)")
        app.staticTexts["bekci.app"].firstMatch.tap()
        sleep(1)
        snap("03-olay-ayrinti-\(tag)")
        app.tabBars.buttons["Sunucular"].tap()
        sleep(1)
        snap("04-sunucular-\(tag)")
        app.tabBars.buttons["Hesap"].tap()
        sleep(1)
        snap("05-hesap-\(tag)")
    }

    func testLight() { run(dark: false) }
    func testDark() { run(dark: true) }

    func testCalmAndSignIn() {
        let app = launch(dark: false, scenario: "calm")
        XCTAssertTrue(app.tabBars.buttons["Durum"].waitForExistence(timeout: 30))
        sleep(2)
        snap("06-durum-sorunsuz-acik")
        let app2 = XCUIApplication()
        app2.launchArguments = ["-AppleLanguages", "(tr)", "-AppleLocale", "tr_TR"]
        app.terminate()
        app2.launch()
        XCTAssertTrue(app2.buttons["Giriş yap"].waitForExistence(timeout: 30))
        snap("07-giris-acik")
    }
}
// tetik 3

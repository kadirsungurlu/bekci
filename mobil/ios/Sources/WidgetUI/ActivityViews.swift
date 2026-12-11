import SwiftUI

// Canlı Etkinlik görünümleri (545; MOBIL-TASARIM-2 dili: durum işareti renkli nokta,
// ad, geçen süre). Uygulama da derler: WidgetGallery aynı kilit ekranı görünümünü çizer.

extension IncidentActivityAttributes.ContentState {
    /// Durum işareti rengi: kesinti kırmızı, onaylı/susturulmuş turuncu, düzelme yeşil.
    var tint: Color {
        switch status {
        case "acked", "snoozed": return Theme.degraded
        case "resolved": return Theme.ok
        default: return Theme.down
        }
    }
}

/// Durum noktası (renk + şekil: düzelince onay işareti, renk körlüğü için).
struct ActivityStatusMark: View {
    var state: IncidentActivityAttributes.ContentState
    var size: CGFloat = 10

    var body: some View {
        if state.resolved {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: size + 2, weight: .semibold))
                .foregroundStyle(state.tint)
        } else {
            Circle()
                .fill(state.tint)
                .frame(width: size, height: size)
        }
    }
}

/// Geçen süre: açıkken canlı sayaç, kapanınca toplam süre.
struct ActivityElapsed: View {
    var state: IncidentActivityAttributes.ContentState

    var body: some View {
        if state.resolved, let ended = state.ended {
            Text(Fmt.duration(ended - state.started))
        } else {
            Text(timerInterval: state.startDate...Date.distantFuture, countsDown: false)
        }
    }
}

/// Kilit ekranı ve bildirim merkezi görünümü.
struct ActivityLockView: View {
    var attributes: IncidentActivityAttributes
    var state: IncidentActivityAttributes.ContentState

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            ActivityStatusMark(state: state, size: 12)
            VStack(alignment: .leading, spacing: 2) {
                Text(attributes.title).privacySensitive()
                    .font(.headline)
                    .lineLimit(1)
                HStack(spacing: 6) {
                    Text(state.statusText)
                        .foregroundStyle(state.tint)
                        .fontWeight(.semibold)
                    if let d = state.detailText {
                        Text(d).foregroundStyle(.secondary)
                    }
                }
                .font(.subheadline)
                .lineLimit(1)
            }
            Spacer(minLength: 8)
            ActivityElapsed(state: state)
                .font(.title3.weight(.semibold))
                .monospacedDigit()
                .multilineTextAlignment(.trailing)
                .frame(maxWidth: 96, alignment: .trailing)
                .foregroundStyle(state.resolved ? Color.secondary : Color.primary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .accessibilityElement(children: .combine)
    }
}

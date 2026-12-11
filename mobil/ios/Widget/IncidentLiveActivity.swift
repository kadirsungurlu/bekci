import ActivityKit
import SwiftUI
import WidgetKit

/// Canlı Etkinlik (545): kilit ekranı ve Dynamic Island. Görünümler Sources/WidgetUI/ActivityViews.swift.
struct IncidentLiveActivity: Widget {
    var body: some WidgetConfiguration {
        ActivityConfiguration(for: IncidentActivityAttributes.self) { context in
            ActivityLockView(attributes: context.attributes, state: context.state)
                .activityBackgroundTint(Theme.surface)
                .activitySystemActionForegroundColor(Theme.ink)
                .widgetURL(context.attributes.link)
        } dynamicIsland: { context in
            DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    HStack(spacing: 6) {
                        ActivityStatusMark(state: context.state, size: 10)
                        Text(context.state.statusText)
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(context.state.tint)
                            .lineLimit(1)
                    }
                    .padding(.leading, 4)
                }
                DynamicIslandExpandedRegion(.trailing) {
                    ActivityElapsed(state: context.state)
                        .font(.caption.weight(.semibold))
                        .monospacedDigit()
                        .multilineTextAlignment(.trailing)
                        .frame(maxWidth: 72, alignment: .trailing)
                        .padding(.trailing, 4)
                }
                DynamicIslandExpandedRegion(.bottom) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(context.attributes.title).privacySensitive()
                            .font(.headline)
                            .lineLimit(1)
                        if let d = context.state.detailText {
                            Text(d)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 4)
                }
            } compactLeading: {
                ActivityStatusMark(state: context.state, size: 9)
            } compactTrailing: {
                ActivityElapsed(state: context.state)
                    .font(.caption2.weight(.semibold))
                    .monospacedDigit()
                    .multilineTextAlignment(.trailing)
                    .frame(maxWidth: 52)
            } minimal: {
                ActivityStatusMark(state: context.state, size: 9)
            }
            .widgetURL(context.attributes.link)
            .keylineTint(context.state.tint)
        }
    }
}

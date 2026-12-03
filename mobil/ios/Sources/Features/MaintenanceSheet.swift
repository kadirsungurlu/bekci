import SwiftUI

struct MaintenanceSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    @State private var minutes = 60
    @State private var busy = false
    @State private var failed = false
    private let options = [30, 60, 120, 240]

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 20) {
                Text(L("maint.hint")).font(.body).foregroundStyle(.secondary)
                VStack(spacing: 10) {
                    ForEach(options, id: \.self) { m in
                        Button { minutes = m } label: {
                            HStack {
                                Text(Fmt.duration(m * 60)).font(.body)
                                Spacer()
                                if minutes == m { Image(systemName: "checkmark") }
                            }
                            .padding(.horizontal, 16).frame(minHeight: 50)
                            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(minutes == m ? .isSelected : [])
                    }
                }
                if failed { Text(L("err.action")).font(.subheadline).foregroundStyle(Theme.down) }
                Spacer()
                Button {
                    busy = true
                    Task {
                        let ok = await state.startMaintenance(minutes: minutes, title: L("maint.title"))
                        busy = false
                        if ok { dismiss() } else { failed = true }
                    }
                } label: {
                    if busy { ProgressView() } else { Text(L("maint.confirm")) }
                }
                .buttonStyle(ActionButtonStyle(prominent: true))
                .disabled(busy)
            }
            .padding(20)
            .background(Theme.background)
            .navigationTitle(L("maint.start"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}
